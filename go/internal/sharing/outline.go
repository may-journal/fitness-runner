package sharing

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// outlineMain is the Go check a port starts from. It judges nothing until
// the rule is written, so it can never pass by accident.
//
//go:embed main.go.tmpl
var outlineMain string

// outlineTest fails until its two example repos and the rule are written.
//
//go:embed main_test.go.tmpl
var outlineTest string

// outlineDoc states what the outline's two tests prove.
//
//go:embed requirement.md.tmpl
var outlineDoc string

// Started is what a port starts with.
type Started struct {
	// Files are the paths it wrote, sorted.
	Files []string
	// Listed says the config now lists the check's folder in packages.
	Listed bool
}

// Outline writes the files a port of the script check c starts from, beside
// it, and leaves one that exists as it is. In a repo that states requirements,
// the check becomes a package with a doc of its own.
func Outline(ctx context.Context, c repocheck.Check, root string, tracked []string) (Started, error) {
	if c.Folder == "" {
		return Started{}, fmt.Errorf("%s is a program alone; move its source to %s/%s/ beside a %s first", c.Shown, repocheck.Folder, c.Name, repocheck.Readme)
	}
	dir := filepath.Join(root, filepath.FromSlash(c.Folder))
	fill := strings.NewReplacer("NAME", c.Name, "SUMMARY", repocheck.Summary(c))
	wrote, err := writeNew(dir, map[string]string{"main.go": outlineMain, "main_test.go": outlineTest}, fill)
	started := Started{Files: under(c.Folder, wrote)}
	if err == nil && hasDocs(tracked) {
		err = started.pack(c, root, fill)
	}
	if err != nil {
		return Started{}, err
	}
	return started, goModule(ctx, filepath.Dir(dir))
}

// pack makes the check a package: it writes the starter doc and lists the
// check's folder in the config.
func (s *Started) pack(c repocheck.Check, root string, fill *strings.Replacer) error {
	dir := filepath.Join(root, filepath.FromSlash(c.Folder))
	wrote, err := writeNew(dir, map[string]string{docsFolder + "0001-" + c.Name + ".md": outlineDoc}, fill)
	if err != nil {
		return err
	}
	s.Files = slices.Sorted(slices.Values(append(s.Files, under(c.Folder, wrote)...)))
	s.Listed, err = addPackage(root, c.Folder)
	return err
}

// under is each name as a path in folder.
func under(folder string, names []string) []string {
	var paths []string
	for _, name := range names {
		paths = append(paths, folder+"/"+name)
	}
	return paths
}

// writeNew writes each text to its file in dir, and returns the names of those
// that were not there yet, sorted.
func writeNew(dir string, texts map[string]string, fill *strings.Replacer) ([]string, error) {
	var wrote []string
	for _, name := range slices.Sorted(maps.Keys(texts)) {
		made, err := create(filepath.Join(dir, filepath.FromSlash(name)), fill.Replace(texts[name]))
		if err != nil {
			return nil, err
		}
		if made {
			wrote = append(wrote, name)
		}
	}
	return wrote, nil
}

// create writes text to a new file, or reports that one is there already.
func create(file, text string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return false, err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(text)
	return true, errors.Join(err, f.Close())
}

// goModule gives the checks folder dir a go.mod that requires the check SDK,
// when it has none.
func goModule(ctx context.Context, dir string) error {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return nil
	}
	for _, args := range [][]string{{"mod", "init", "example.com/fitness"}, {"get", "github.com/" + conf.DefaultReleaseRepo + "/go@v1"}} {
		if _, err := output(exec.CommandContext(ctx, "go", args...), dir); err != nil {
			return err
		}
	}
	return nil
}
