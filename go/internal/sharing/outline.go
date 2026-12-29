package sharing

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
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

// Outline writes the Go files a port of the script check c starts from, beside
// it, and returns the paths it wrote. A file that exists stays as it is.
func Outline(ctx context.Context, c repocheck.Check, root string) ([]string, error) {
	if c.Folder == "" {
		return nil, fmt.Errorf("%s is a program alone; move its source to %s/%s/ beside a %s first", c.Shown, repocheck.Folder, c.Name, repocheck.Readme)
	}
	fill := strings.NewReplacer("NAME", c.Name, "SUMMARY", repocheck.Summary(c))
	var wrote []string
	for name, text := range map[string]string{"main.go": fill.Replace(outlineMain), "main_test.go": outlineTest} {
		file := c.Folder + "/" + name
		made, err := create(filepath.Join(root, filepath.FromSlash(file)), text)
		if err != nil {
			return nil, err
		}
		if made {
			wrote = append(wrote, file)
		}
	}
	return wrote, goModule(ctx, filepath.Join(root, filepath.FromSlash(filepath.Dir(c.Folder))))
}

// create writes text to a new file, or reports that one is there already.
func create(file, text string) (bool, error) {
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
