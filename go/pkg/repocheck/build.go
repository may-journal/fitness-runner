package repocheck

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// Build returns the cached program for a Go check or builds one, keyed by its
// sources, Go version, platform and fitness version.
func Build(c Check, cache, version string, log io.Writer) (string, error) {
	paths, errs := BuildAll([]Check{c}, cache, version, log)
	return paths[c.Name], errs[c.Name]
}

// BuildAll returns the program of each check, building the Go ones not yet
// in the cache, one go command per module. Should that command fail, each
// of its checks builds alone, so each error names its check.
func BuildAll(checks []Check, cache, version string, log io.Writer) (map[string]string, map[string]error) {
	b := builds{cache: cache, version: version, modules: map[string]string{},
		paths: map[string]string{}, errs: map[string]error{}, missing: map[string][]Check{}}
	for _, c := range checks {
		b.find(c)
	}
	groups := slices.Collect(maps.Values(b.missing))
	built := par.Map(len(groups), par.Processes(), func(i int) map[string]error { return buildGroup(groups[i], b.paths, log) })
	for _, errs := range built {
		maps.Copy(b.errs, errs)
	}
	return b.paths, b.errs
}

// builds is one BuildAll call: each module's hash, each check's program
// or error, and the Go checks of each module the cache lacks.
type builds struct {
	cache, version string
	modules        map[string]string
	paths          map[string]string
	errs           map[string]error
	missing        map[string][]Check
}

// find names c's program, and marks a Go one the cache lacks as missing.
func (b *builds) find(c Check) {
	if c.Source == "" {
		b.paths[c.Name] = c.Path
		return
	}
	out, err := b.out(c)
	b.paths[c.Name], b.errs[c.Name] = out, err
	if err != nil {
		return
	}
	if !isFile(out) {
		b.missing[c.Module] = append(b.missing[c.Module], c)
		return
	}
	// The engine's daily prune deletes a build left unused for 30 days.
	now := time.Now()
	_ = os.Chtimes(filepath.Dir(out), now, now)
}

// buildGroup builds one module's missing checks together, or else side by
// side, one go command each, and returns each check's error.
func buildGroup(group []Check, paths map[string]string, log io.Writer) map[string]error {
	for _, c := range group {
		fmt.Fprintf(log, "fitness: building %s with go\n", c.Shown)
	}
	errs := map[string]error{}
	if len(group) > 1 && goBuildAll(group, paths) == nil {
		return errs
	}
	alone := par.Map(len(group), par.Processes(), func(i int) error { return goBuild(group[i], paths[group[i].Name]) })
	for i, c := range group {
		errs[c.Name] = alone[i]
	}
	return errs
}

// out is where the cache keeps c's program, keyed by its module's sources,
// its folder, the Go setup and the fitness version.
func (b *builds) out(c Check) (string, error) {
	if _, err := exec.LookPath("go"); err != nil {
		return "", fmt.Errorf("local check %s is Go source, and go is not on PATH; install Go from https://go.dev/dl, or commit an executable %s/%s instead", c.Shown, c.Shown, Program)
	}
	sources, err := b.module(c.Module)
	if err != nil {
		return "", fmt.Errorf("local check %s: %w", c.Shown, err)
	}
	env, err := goEnv()
	if err != nil {
		return "", fmt.Errorf("local check %s: go env: %w", c.Shown, err)
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s", b.version, env, filepath.Base(c.Source), sources)
	return filepath.Join(b.cache, "checks", hex.EncodeToString(h.Sum(nil))[:16], c.Name), nil
}

// module hashes the module folder once per BuildAll call.
func (b *builds) module(folder string) (string, error) {
	if sum, ok := b.modules[folder]; ok {
		return sum, nil
	}
	sum, err := moduleHash(folder)
	if err == nil {
		b.modules[folder] = sum
	}
	return sum, err
}

// goEnv is the Go version, platform and flags a build depends on, asked of
// go once per process.
var goEnv = sync.OnceValues(func() ([]byte, error) {
	return exec.Command("go", "env", "GOVERSION", "GOOS", "GOARCH", "GOFLAGS").Output()
})

// noVCS keeps go build from running git to stamp a check. Its `git status`
// would refresh the index, and the run's shared file list would go stale.
const noVCS = "-buildvcs=false"

// goBuildAll builds one module's checks with one go command into a
// temporary folder. Each program then moves into place whole.
func goBuildAll(group []Check, paths map[string]string) error {
	// The folder sits beside checks, so no reader of checks meets it.
	dir := filepath.Dir(filepath.Dir(filepath.Dir(paths[group[0].Name])))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, "build-*.tmp")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	args := []string{"build", noVCS, "-o", tmp + string(filepath.Separator)}
	for _, c := range group {
		args = append(args, "./"+filepath.Base(c.Source))
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = group[0].Module
	if err := cmd.Run(); err != nil {
		return err
	}
	return moveBuilt(tmp, group, paths)
}

// moveBuilt renames each program go wrote to tmp into its cache folder, so a
// concurrent run never starts a half-written one.
func moveBuilt(tmp string, group []Check, paths map[string]string) error {
	for _, c := range group {
		out := paths[c.Name]
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(tmp, filepath.Base(c.Source)), out); err != nil {
			return err
		}
	}
	return nil
}

// goBuild builds the check into out through a renamed temporary file, so a
// concurrent run never starts a half-written program.
func goBuild(c Check, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), c.Name+".*.tmp")
	if err != nil {
		return err
	}
	_ = tmp.Close()
	defer os.Remove(tmp.Name())
	cmd := exec.Command("go", "build", noVCS, "-o", tmp.Name(), "./"+filepath.Base(c.Source))
	cmd.Dir = c.Module
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("local check %s does not build; fix it so `go -C %s build ./%s` passes:\n%s", c.Shown, filepath.Dir(c.Shown), filepath.Base(c.Shown), strings.TrimSpace(output.String()))
	}
	return os.Rename(tmp.Name(), out)
}

// moduleHash hashes every file of module that can change what go builds.
func moduleHash(module string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(module, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return hiddenDir(module, path, d.Name())
		}
		return hashInput(h, module, path)
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

// hiddenDir skips a dot folder below the module, which go never builds.
func hiddenDir(module, path, name string) error {
	if path != module && strings.HasPrefix(name, ".") {
		return filepath.SkipDir
	}
	return nil
}

// hashInput hashes path into h when it can change what go builds.
func hashInput(h io.Writer, module, path string) error {
	if !buildInput(filepath.Base(path)) {
		return nil
	}
	return hashFile(h, module, path)
}

// buildInput reports whether a file of name can change what go builds.
func buildInput(name string) bool {
	return strings.HasSuffix(name, ".go") || name == "go.mod" || name == "go.sum"
}

// hashFile writes path, relative to module, and its content into h.
func hashFile(h io.Writer, module, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(module, path)
	if err != nil {
		return err
	}
	fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), len(data))
	_, err = h.Write(data)
	return err
}
