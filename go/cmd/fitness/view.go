package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/may-journal/fitness-runner/go/internal/findings"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// runView runs `fitness view <check> [--out <file>]`. It draws the check's
// findings over each flagged file, before and after its --fix, and prints
// the page's path.
func runView(args []string) int {
	path, err := view(args)
	if err != nil {
		report.Error("fitness view", err)
		return 1
	}
	if path != "" {
		fmt.Println(path)
	}
	return 0
}

// view writes the page and returns its path. It returns "" when the check
// set no finding, so there is nothing to draw.
func view(args []string) (string, error) {
	check, out, err := viewArgs(args)
	if err != nil {
		return "", err
	}
	root, err := repoRoot()
	if err != nil {
		return "", err
	}
	page, err := drawView(root, check)
	if err != nil || page == nil {
		return "", err
	}
	return writeView(out, check, page)
}

// viewUsage is the error for arguments view cannot read.
var viewUsage = errors.New("use fitness view <check> [--out <file>]")

// viewArgs reads `<check> [--out <file>]`.
func viewArgs(args []string) (check, out string, err error) {
	if len(args) == 0 || !checkName.MatchString(args[0]) {
		return "", "", viewUsage
	}
	flags := flag.NewFlagSet("view", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&out, "out", "", "")
	if flags.Parse(args[1:]) != nil || flags.NArg() > 0 {
		return "", "", viewUsage
	}
	return args[0], out, nil
}

// repoRoot is the top of the git repo holding the working folder.
func repoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return gitx.Repo(wd).Toplevel()
}

// drawView runs the check and draws its page, or returns nil when it set no
// finding. One that names no file is listed in words.
func drawView(root, check string) ([]byte, error) {
	found, err := checkFindings(root, check)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		fmt.Fprintf(os.Stderr, "fitness view: %s set no finding, so there is nothing to draw\n", check)
		return nil, nil
	}
	var sources []findings.Source
	if files := findings.Flagged(found); len(files) > 0 {
		if sources, err = fixedSources(root, check, files); err != nil {
			return nil, err
		}
	}
	var page bytes.Buffer
	err = findings.Write(&page, check, found, sources)
	return page.Bytes(), err
}

// writeView writes page to path, making its folder, and returns path. With
// no path it writes <check>.html in a new temp folder, so runs never share one.
func writeView(path, check string, page []byte) (string, error) {
	if path == "" {
		dir, err := os.MkdirTemp("", "fitness-view-")
		if err != nil {
			return "", err
		}
		path = filepath.Join(dir, check+".html")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, page, 0o644)
}

// checkFindings runs `fitness check <check> --format=json` in root and
// returns the check's own findings. A failing check exits non-zero, so only
// output that is no report is an error.
func checkFindings(root, check string) ([]checkkit.Finding, error) {
	cmd, err := selfCommand(root, "check", check, allFlag, "--format=json")
	if err != nil {
		return nil, err
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	var r runReport
	if err := json.NewDecoder(&stdout).Decode(&r); err != nil {
		return nil, fmt.Errorf("fitness check %s gave no report: %v\n%s", check, err, stderr.String())
	}
	for _, c := range r.Checks {
		if c.Name == check {
			return c.Findings, nil
		}
	}
	return nil, nil
}

// fixedSources reads each flagged file as the run read it, and as
// `fitness check <check> --fix` leaves it on a copy of the repo.
func fixedSources(root, check string, files []string) ([]findings.Source, error) {
	copied, err := os.MkdirTemp("", "fitness-view-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(copied)
	cmd, err := selfCommand(copied, "check", check, allFlag, "--fix")
	if err == nil {
		err = copyRepo(root, copied)
	}
	if err != nil {
		return nil, err
	}
	_ = cmd.Run() // A check may still fail after its fix; the files say what it did.
	sources := make([]findings.Source, len(files))
	for i, f := range files {
		sources[i] = source(root, copied, f)
	}
	return sources, nil
}

// source reads file in root and in the fixed copy. A file the copy lacks,
// such as an ignored one, shows before only, since the fix never saw it.
func source(root, copied, file string) findings.Source {
	before, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	after, err := os.ReadFile(filepath.Join(copied, filepath.FromSlash(file)))
	return findings.Source{Path: file, Before: string(before), After: string(after), Fixed: err == nil && !bytes.Equal(before, after)}
}

// selfCommand is this fitness, run in dir with args. It drops the variables
// that report to a GitHub Actions job, so the job's summary stays alone.
func selfCommand(dir string, args ...string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, args...)
	cmd.Dir, cmd.Env = dir, os.Environ()
	for _, name := range []string{"GITHUB_ACTIONS", "GITHUB_STEP_SUMMARY", "GITHUB_ENV", "GITHUB_OUTPUT", "GITHUB_BASE_REF"} {
		cmd.Env = withoutVar(cmd.Env, name)
	}
	return cmd, nil
}

// copyRepo copies root's tracked and new files git does not ignore into
// dst. It makes dst a git repo holding them, so a check judges the copy alike.
func copyRepo(root, dst string) error {
	files, err := gitx.Repo(root).FilesUnder(".")
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := copyFile(root, dst, f); err != nil {
			return err
		}
	}
	return gitAddAll(dst)
}

// gitAddAll makes dir a git repo and adds every file in it.
func gitAddAll(dir string) error {
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			return fmt.Errorf("git %v in the copy: %v: %s", args, err, out)
		}
	}
	return nil
}

// copyFile copies the file rel from root into dst with its mode, or a
// symlink as a symlink. A path that is gone or a folder is skipped.
func copyFile(root, dst, rel string) error {
	src, to := filepath.Join(root, rel), filepath.Join(dst, rel)
	info, err := os.Lstat(src)
	if skipped(info, err) {
		return nil
	}
	if err == nil {
		err = os.MkdirAll(filepath.Dir(to), 0o755)
	}
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return copyLink(src, to, rel)
	}
	return copyData(src, to, info.Mode().Perm())
}

// skipped reports whether a listed path is gone or a folder.
func skipped(info fs.FileInfo, err error) bool {
	return errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir())
}

// copyLink copies the symlink src at rel as a symlink. A link that points
// out of the repo stays out of the copy, so --fix never writes through it.
func copyLink(src, dst, rel string) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	if filepath.IsAbs(target) || !filepath.IsLocal(filepath.Join(filepath.Dir(rel), target)) {
		return nil
	}
	return os.Symlink(target, dst)
}

// copyData copies src's bytes into dst with mode.
func copyData(src, dst string, mode fs.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, mode)
}
