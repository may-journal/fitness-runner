package sharing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// Lifted is a check copied into a clone of the checks repo.
type Lifted struct {
	// Name is the check's name, and Summary its README's first sentence.
	Name, Summary string
	// Clone is the folder of the clone.
	Clone string
	// Folder is the check's folder in the clone, relative to it.
	Folder string
	// Files are the copied files, relative to the clone.
	Files []string
	// Program is the check, built in the clone.
	Program string
	// Tested says whether the check has unit tests, which then passed.
	Tested bool
}

// Lift clones the checks repo into dir, copies c's folder into it, builds
// the check there and runs its tests. It fails when either does not pass.
func Lift(ctx context.Context, c repocheck.Check, root, checksRepo, dir string) (Lifted, error) {
	l := Lifted{Name: c.Name, Summary: repocheck.Summary(c), Clone: filepath.Join(dir, "clone"),
		Folder: "cmd/" + checkkit.BinPrefix + c.Name, Program: filepath.Join(dir, checkkit.BinPrefix+c.Name)}
	if _, err := git(ctx, dir, "clone", "--quiet", "--single-branch", remote(checksRepo), l.Clone); err != nil {
		return l, err
	}
	if _, err := os.Stat(filepath.Join(l.Clone, l.Folder)); err == nil {
		return l, fmt.Errorf("%s already holds %s; delete %s and run the shared one", checksRepo, l.Folder, c.Shown)
	}
	if err := errors.Join(l.copy(c, root), l.adapt()); err != nil {
		return l, err
	}
	return l, l.prove(ctx)
}

// copy writes c's tracked files into the clone, so a stray local file never
// goes along.
func (l *Lifted) copy(c repocheck.Check, root string) error {
	files, err := gitx.Repo(root).TrackedFiles()
	if err != nil {
		return err
	}
	for _, rel := range shareable(c, files) {
		if err := l.write(path.Join(l.Folder, rel), filepath.Join(root, c.Folder, rel)); err != nil {
			return err
		}
	}
	if len(l.Files) == 0 {
		return fmt.Errorf("git tracks no file in %s, and only tracked files are shared; add them first", c.Folder)
	}
	return nil
}

// shareable is each of c's files among files, relative to its folder, but its
// settings, which belong to its repo.
func shareable(c repocheck.Check, files []string) []string {
	var own []string
	for _, file := range files {
		if rel, ok := strings.CutPrefix(file, c.Folder+"/"); ok && rel != configFile {
			own = append(own, rel)
		}
	}
	return own
}

// write copies the file at from to the clone's path to. A link is refused,
// since what it points to may be no part of the check.
func (l *Lifted) write(to, from string) error {
	if info, err := os.Lstat(from); err != nil || !info.Mode().IsRegular() {
		return errors.Join(fmt.Errorf("%s is no regular file, so it cannot be shared", from), err)
	}
	raw, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return l.add(to, raw)
}

// add writes one file of the clone, relative to it, and lists it.
func (l *Lifted) add(name string, text []byte) error {
	full := filepath.Join(l.Clone, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	l.Files = append(l.Files, name)
	return os.WriteFile(full, text, 0o644)
}

// prove builds the check in the clone and runs its tests.
func (l *Lifted) prove(ctx context.Context) error {
	if _, err := output(exec.CommandContext(ctx, "go", "build", "-o", l.Program, "./"+l.Folder), l.Clone); err != nil {
		return fmt.Errorf("%s does not build in the checks repo, so make it need only the check SDK: %w", l.Name, err)
	}
	l.Tested = slices.ContainsFunc(l.Files, func(f string) bool { return strings.HasSuffix(f, "_test.go") })
	if _, err := output(exec.CommandContext(ctx, "go", "test", "./"+l.Folder+"/..."), l.Clone); err != nil {
		return fmt.Errorf("%s fails its tests in the checks repo: %w", l.Name, err)
	}
	return nil
}

// Texts are the files Lift copied or added, by path.
func (l *Lifted) Texts() (map[string]string, error) {
	texts := map[string]string{}
	for _, file := range l.Files {
		raw, err := os.ReadFile(filepath.Join(l.Clone, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		texts[file] = string(raw)
	}
	return texts, nil
}

// Findings is how many problems the check at program finds in the repo at
// folder. A check that cannot judge there is an error.
func Findings(ctx context.Context, program, folder string) (int, error) {
	cmd := exec.CommandContext(ctx, program, "--root", folder)
	cmd.Dir = folder
	o := checkkit.Exec(cmd)
	var result checkkit.Result
	err := json.Unmarshal(checkkit.LastJSONLine([]byte(o.Stdout)), &result)
	if err != nil || o.Code == checkkit.ExitInternal {
		return 0, fmt.Errorf("cannot judge %s: %s", filepath.Base(folder), strings.TrimSpace(o.Stderr+strings.Join(result.Info, " ")))
	}
	return max(len(result.Errors), len(result.Findings)), nil
}
