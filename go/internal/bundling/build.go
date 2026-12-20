// Package bundling builds a Go module's check programs into one bundle
// program per platform, as `fitness bundle` does. Each archive holds the
// program and the index of its checks (go/pkg/bundle).
//
// The build copies the module and turns each check's `package main` into a
// package whose Main is the old main. It then adds a program that hands every
// check to bundle.Main. The module must require a fitness-runner/go
// release that holds bundle.
//
// cspell:ignore trimpath
package bundling

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/bundle"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// Platforms are the platforms a bundle builds for when none are named.
var Platforms = []string{"darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64"}

// DefaultChecks is the glob, relative to the module, of the check program
// folders a bundle holds when none is named.
const DefaultChecks = "cmd/" + checkkit.BinPrefix + "*"

// mainFolder is the folder, at the copy's root, of the generated program.
const mainFolder = "fitness-bundle-main"

// versionPattern matches a bundle version, such as v1.2.3.
var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Options says what to build.
type Options struct {
	// Module is the folder of the Go module that holds the checks.
	Module string
	// Checks is the glob, relative to Module, of the check folders.
	Checks string
	// Version is the bundle's version, such as v1.2.3.
	Version string
	// Out is the folder the archives and their SHA-256 files go to.
	Out string
	// Platforms are the GOOS-GOARCH pairs to build.
	Platforms []string
	// Log receives one line per archive, and must not be nil.
	Log io.Writer
}

// check is one check program folder and the name it runs under.
type check struct {
	name, dir string
}

// Build writes one archive and one SHA-256 file per platform into Out, and
// returns the archive paths in platform order.
func Build(ctx context.Context, o Options) ([]string, error) {
	module, checks, err := plan(o)
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "fitness-bundle-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "src")
	if err := prepare(ctx, module, src, checks); err != nil {
		return nil, err
	}
	index, err := describeAll(ctx, src, work, o.Version, checks)
	if err != nil {
		return nil, err
	}
	return archiveAll(ctx, src, work, index, o)
}

// plan checks o's version and finds the module and its check folders.
func plan(o Options) (string, []check, error) {
	if !versionPattern.MatchString(o.Version) {
		return "", nil, fmt.Errorf("bundle version %q is not a release such as v1.2.3", o.Version)
	}
	module, err := filepath.Abs(o.Module)
	if err != nil {
		return "", nil, err
	}
	checks, err := findChecks(module, cmp.Or(o.Checks, DefaultChecks))
	return module, checks, err
}

// findChecks lists the check folders glob matches under module, in name
// order. A folder holding no Go program is left out.
func findChecks(module, glob string) ([]check, error) {
	dirs, err := filepath.Glob(filepath.Join(module, filepath.FromSlash(glob)))
	if err != nil {
		return nil, err
	}
	var checks []check
	for _, dir := range slices.DeleteFunc(dirs, notProgram) {
		rel, _ := filepath.Rel(module, dir)
		checks = append(checks, check{name: strings.TrimPrefix(filepath.Base(dir), checkkit.BinPrefix), dir: filepath.ToSlash(rel)})
	}
	if len(checks) == 0 {
		return nil, fmt.Errorf("no check program matches %s in %s", glob, module)
	}
	slices.SortFunc(checks, func(a, b check) int { return strings.Compare(a.name, b.name) })
	return checks, nil
}

// notProgram reports whether dir is no folder holding a Go file that is not
// a test.
func notProgram(dir string) bool {
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	return !slices.ContainsFunc(files, func(f string) bool { return !strings.HasSuffix(f, "_test.go") })
}

// prepare copies module into src, makes each check a package and writes
// the bundle's own program.
func prepare(ctx context.Context, module, src string, checks []check) error {
	if err := copyModule(module, src); err != nil {
		return err
	}
	if err := absoluteReplaces(ctx, module, src); err != nil {
		return err
	}
	if err := asPackages(src, checks); err != nil {
		return err
	}
	path, err := modulePath(src)
	if err != nil {
		return err
	}
	return writeMain(filepath.Join(src, mainFolder), path, checks)
}

// asPackages makes each check in src a package.
func asPackages(src string, checks []check) error {
	for _, c := range checks {
		if err := asPackage(filepath.Join(src, filepath.FromSlash(c.dir))); err != nil {
			return fmt.Errorf("check %s: %w", c.name, err)
		}
	}
	return nil
}

// modulePath is the module path go.mod in dir declares.
func modulePath(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", errors.New("go.mod declares no module")
}

// writeMain writes the bundle's program, which maps each check's name to
// its Main. A module with a folder of that name fails.
func writeMain(dir, module string, checks []check) error {
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("the module already has a %s folder, where the bundle's program goes", mainFolder)
	}
	var b strings.Builder
	b.WriteString("// Command fitness-bundle runs every check of this bundle; `fitness bundle` wrote it.\npackage main\n\nimport (\n")
	b.WriteString("\t\"github.com/may-journal/fitness-runner/go/pkg/bundle\"\n")
	for i, c := range checks {
		fmt.Fprintf(&b, "\tc%d %s\n", i, strconv.Quote(module+"/"+c.dir))
	}
	b.WriteString(")\n\nfunc main() {\n\tbundle.Main(map[string]func(){\n")
	for i, c := range checks {
		fmt.Fprintf(&b, "\t\t%s: c%d.Main,\n", strconv.Quote(c.name), i)
	}
	b.WriteString("\t})\n}\n")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "main.go"), []byte(b.String()), 0o644)
}

// describeAll builds the program for this machine and reads each check's
// --describe line into the index.
func describeAll(ctx context.Context, src, work, version string, checks []check) (bundle.Index, error) {
	program := filepath.Join(work, "host", bundle.Program)
	if err := build(ctx, src, program, runtime.GOOS, runtime.GOARCH); err != nil {
		return bundle.Index{}, err
	}
	described, err := par.MapErr(ctx, len(checks), par.Processes(), func(ctx context.Context, i int) (checkkit.Describe, error) {
		return describe(ctx, program, checks[i].name)
	})
	if err != nil {
		return bundle.Index{}, err
	}
	return bundle.Index{Format: bundle.Format, Version: version, Checks: described}, nil
}

// describe runs one check's --describe through the bundle program.
func describe(ctx context.Context, program, name string) (checkkit.Describe, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, program, "check", name, "--describe")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return checkkit.Describe{}, fmt.Errorf("check %s --describe: %v: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	var d checkkit.Describe
	if err := json.Unmarshal(checkkit.LastJSONLine(stdout.Bytes()), &d); err != nil {
		return checkkit.Describe{}, fmt.Errorf("check %s --describe: %w", name, err)
	}
	d.Name = name
	return d, nil
}

// archiveAll builds the program for each platform and writes its archive
// and SHA-256 file.
func archiveAll(ctx context.Context, src, work string, index bundle.Index, o Options) ([]string, error) {
	indexData, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(o.Out, 0o755); err != nil {
		return nil, err
	}
	var assets []string
	for _, platform := range cmpSlice(o.Platforms, Platforms) {
		asset, err := archiveOne(ctx, src, work, platform, append(indexData, '\n'), o)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(o.Log, "fitness bundle: wrote %s with %d checks\n", asset, len(index.Checks))
		assets = append(assets, asset)
	}
	return assets, nil
}

// cmpSlice is a, or b when a is empty.
func cmpSlice(a, b []string) []string {
	if len(a) == 0 {
		return b
	}
	return a
}

// archiveOne builds the program for platform and writes its archive.
func archiveOne(ctx context.Context, src, work, platform string, index []byte, o Options) (string, error) {
	goos, goarch, ok := strings.Cut(platform, "-")
	if !ok {
		return "", fmt.Errorf("platform %q is not GOOS-GOARCH, such as darwin-arm64", platform)
	}
	program := filepath.Join(work, platform, bundle.Program)
	if err := build(ctx, src, program, goos, goarch); err != nil {
		return "", err
	}
	return writeArchive(o.Out, bundle.Asset(o.Version, platform), program, index)
}

// build compiles the bundle's program in src for goos and goarch.
func build(ctx context.Context, src, out, goos, goarch string) error {
	env := []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0", "GOWORK=off"}
	_, err := goCommand(ctx, src, env, "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./"+mainFolder)
	return err
}

// goCommand runs go with args in dir and returns its stdout, or an error
// holding its stderr.
func goCommand(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &stdout, &stderr
	cmd.Env = append(os.Environ(), env...)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
