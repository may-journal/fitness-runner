// cspell:ignore worktree
package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// What the fix's own tests did on the causing PR.
const (
	// testNone: the fix changed no test file.
	testNone = "none"
	// testSkipped: its tests are not Go and no --test command was given.
	testSkipped = "skipped"
	// testPass: they pass on the cause, so they miss the bug there.
	testPass = "pass"
	// testFail: they fail on the cause and pass on the fix.
	testFail = "fail"
	// testBroken: they fail on the cause and on the fix too.
	testBroken = "broken"
	// testBuildError: they do not build on the cause, or on the fix.
	testBuildError = "build-error"
	// testTimeout: they ran past --timeout on the cause, or on the fix.
	testTimeout = "timeout"
)

// testFunc is a Go test a diff adds or changes.
var testFunc = regexp.MustCompile(`(?m)^\+func (Test\w*)\(`)

// fixTests runs the fix's version of its test files on the causing PR. When
// they fail there, it runs them on the fix too.
func fixTests(o options, b bug) (string, error) {
	tests, err := testFiles(o.root, b.FixCommit)
	if err != nil || len(tests) == 0 {
		return testNone, err
	}
	onCause, err := runTests(o, b.CauseCommit, b.FixCommit, tests)
	if err != nil || onCause != testFail {
		return onCause, err
	}
	return passAtFix(o, b, tests)
}

// passAtFix tells a test failure at the cause from tests that fail at the
// fix too. Tests that time out or do not build at the fix say so.
func passAtFix(o options, b bug, tests []string) (string, error) {
	onFix, err := runTests(o, b.FixCommit, b.FixCommit, tests)
	switch {
	case err != nil:
		return testBroken, err
	case onFix == testPass:
		return testFail, nil
	case onFix == testTimeout || onFix == testBuildError:
		return onFix, nil
	}
	return testBroken, nil
}

// testFiles lists the tests and test data the fix added or changed.
func testFiles(root, fix string) ([]string, error) {
	files, err := changedFiles(root, fix)
	return slices.DeleteFunc(files, func(f string) bool { return !isTest(f) }), err
}

// runTests writes the fix's test files into a checkout of rev and runs them,
// with --test or as Go tests.
func runTests(o options, rev, fix string, tests []string) (string, error) {
	tree, done, err := checkout(o.root, rev)
	if err != nil {
		return "", err
	}
	defer done()
	if err := overlay(o.root, tree, fix, tests); err != nil {
		return "", err
	}
	if o.test != "" {
		env := []string{"FIX_TEST_FILES=" + strings.Join(tests, "\n")}
		r, err := runIn(o.ctx, tree, o.timeout, env, "sh", "-c", o.test)
		return r.outcome(), err
	}
	return goTests(o, tree, fix, tests)
}

// overlay writes each file as fix has it into tree.
func overlay(root, tree, fix string, files []string) error {
	for _, f := range files {
		content, err := git(root, "show", fix+":"+f)
		if err != nil {
			return err
		}
		target := filepath.Join(tree, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// goTests runs the Go tests the fix added or changed in each folder.
func goTests(o options, tree, fix string, tests []string) (string, error) {
	folders := testsByFolder(o.root, fix, tests)
	if len(folders) == 0 {
		return testSkipped, nil
	}
	for _, dir := range slices.Sorted(maps.Keys(folders)) {
		r, err := runIn(o.ctx, filepath.Join(tree, filepath.FromSlash(dir)), o.timeout, nil, "go", goTestArgs(folders[dir])...)
		if err != nil || r.outcome() != testPass {
			return r.outcome(), err
		}
	}
	return testPass, nil
}

// testsByFolder maps each folder of a Go test file the fix changed to the
// tests it added or changed there. A folder with a file whose diff names no
// test maps to none, so its whole package runs.
func testsByFolder(root, fix string, tests []string) map[string][]string {
	folders, whole := map[string][]string{}, map[string]bool{}
	for _, f := range slices.DeleteFunc(slices.Clone(tests), func(f string) bool { return !strings.HasSuffix(f, "_test.go") }) {
		names := testNames(root, fix, f)
		folders[path.Dir(f)] = append(folders[path.Dir(f)], names...)
		whole[path.Dir(f)] = whole[path.Dir(f)] || len(names) == 0
	}
	for dir := range whole {
		if whole[dir] {
			folders[dir] = nil
		}
	}
	return folders
}

// goTestArgs runs names in the current folder, or its whole package when
// there are none.
func goTestArgs(names []string) []string {
	args := []string{"test", "-count=1"}
	if len(names) > 0 {
		args = append(args, "-run", "^("+strings.Join(names, "|")+")$")
	}
	return append(args, ".")
}

// testNames lists the Go tests the fix added or changed in file.
func testNames(root, fix, file string) []string {
	diff, _ := git(root, "diff", "-U0", "--no-color", "--no-ext-diff", fix+"^", fix, "--", file)
	var names []string
	for _, m := range testFunc.FindAllStringSubmatch(diff, -1) {
		names = append(names, m[1])
	}
	return names
}

// changedFiles lists the files sha added or modified, read as NUL ended
// names so a name with a space or quote stays whole.
func changedFiles(root, sha string) ([]string, error) {
	out, err := git(root, "-c", "core.quotePath=false", "diff", "--name-only", "-z", "--no-color", "--no-ext-diff", "--no-renames", "--diff-filter=AM", sha+"^", sha)
	return slices.DeleteFunc(strings.Split(out, "\x00"), func(f string) bool { return f == "" }), err
}

// existing keeps the files that exist at rev.
func existing(root, rev string, files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool {
		_, err := git(root, "cat-file", "-e", rev+":"+f)
		return err != nil
	})
}

// checkout adds a detached worktree of rev in a new temporary folder. It
// returns the folder and the func that removes it.
func checkout(root, rev string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "fitness-bugs-")
	if err != nil {
		return "", nil, err
	}
	if _, err := git(root, "worktree", "add", "-q", "--detach", "--force", dir, rev); err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	return dir, func() {
		_, _ = git(root, "worktree", "remove", "--force", dir)
		_ = os.RemoveAll(dir)
	}, nil
}

// result is what one command did.
type result struct {
	stdout   []byte
	output   []byte
	code     int
	timedOut bool
}

// outcome reads a test command's result.
func (r result) outcome() string {
	switch {
	case r.timedOut:
		return testTimeout
	case r.code == 0:
		return testPass
	case bytes.Contains(r.output, []byte("[build failed]")) || bytes.Contains(r.output, []byte("[setup failed]")):
		return testBuildError
	}
	return testFail
}

// runIn runs name in dir with env added, stopping it after timeout. Only a
// command that cannot start is an error.
func runIn(parent context.Context, dir string, timeout time.Duration, env []string, name string, args ...string) (result, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = dir, append(os.Environ(), env...), 10*time.Second
	var stdout bytes.Buffer
	var output lockedBuffer
	cmd.Stdout, cmd.Stderr = io.MultiWriter(&stdout, &output), &output
	err := cmd.Run()
	r := result{stdout: stdout.Bytes(), output: output.buf.Bytes(), timedOut: ctx.Err() != nil}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		r.code = exit.ExitCode()
		return r, nil
	}
	if r.timedOut {
		return r, nil
	}
	return r, err
}

// lockedBuffer is a buffer two goroutines may write at once. Exec does that
// when stdout and stderr go to two writers that share it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p under the lock.
func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
