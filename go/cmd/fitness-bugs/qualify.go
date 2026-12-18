package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// minFixes is how many fix and revert PRs a repo needs for its own bug set.
const minFixes = 20

// errTooFew fails qualify for a repo with too short a fix history.
var errTooFew = errors.New("too few fix and revert PRs for a bug set")

// qualify counts the fix and revert PRs on a repo's branch and fails when
// there are fewer than minFixes. --repo names a GitHub repo to read instead
// of --root, through a clone that holds no file contents.
func qualify(o options) error {
	root, done, err := qualifyRoot(o)
	if err != nil {
		return err
	}
	defer done()
	n, err := fixCount(root, o.ref)
	if err != nil {
		return err
	}
	if n < minFixes {
		fmt.Printf("%d fix and revert PRs: a bug set needs %d.\n", n, minFixes)
		return errTooFew
	}
	fmt.Printf("%d fix and revert PRs: enough for a bug set, which needs %d.\n", n, minFixes)
	return nil
}

// qualifyRoot is the repo qualify reads: --root, or a clone of --repo it
// removes when done.
func qualifyRoot(o options) (string, func(), error) {
	if o.repo == "" {
		return o.root, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "fitness-bugs-clone-")
	if err != nil {
		return "", nil, err
	}
	clone := exec.Command("gh", "repo", "clone", o.repo, dir, "--", "-q", "--filter=blob:none", "--no-checkout")
	if out, err := clone.CombinedOutput(); err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, fmt.Errorf("gh repo clone %s: %w\n%s", o.repo, err, out)
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

// fixCount counts the fix and revert PRs on the branch.
func fixCount(root, ref string) (int, error) {
	commits, err := history(root, ref)
	n := 0
	for _, c := range commits {
		if _, ok := fixOf(c); ok {
			n++
		}
	}
	return n, err
}
