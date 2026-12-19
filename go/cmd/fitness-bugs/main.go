// Command fitness-bugs builds a bug set from a repository's merged fix and
// revert PRs and scores a fitness build against it. scripts/bug-set.sh runs
// it; its header lists the subcommands and flags.
//
// `build` pairs each fix with the PR that caused it. It keeps every pair a
// person already marked, and `mark` records their verdicts. `score` runs
// fitness and the fix's own tests on each verified causing PR.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

func main() {
	os.Exit(command(os.Args[1:]))
}

// command runs one subcommand and returns its exit code.
func command(args []string) int {
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "fitness-bugs: "+err.Error())
		return 1
	}
	return 0
}

// options are the flags every subcommand shares; each reads the ones it
// needs.
type options struct {
	root    string
	set     string
	out     string
	ref     string
	fitness string
	label   string
	test    string
	timeout time.Duration
	// ctx stops score's commands when the user interrupts it.
	ctx  context.Context
	jobs int
	// args are passed to fitness after its own flags.
	args []string
}

// subcommands maps each name to the code that runs it.
var subcommands = map[string]func(options) error{
	"build": build,
	"score": score,
	"mark":  mark,
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("use build, mark or score")
	}
	sub, ok := subcommands[args[0]]
	if !ok {
		return fmt.Errorf("unknown command %q: use build, mark or score", args[0])
	}
	o, err := parse(args[0], args[1:])
	if err != nil {
		return err
	}
	if on, err := conf.BugSetOn(o.root); !on {
		return cmp.Or(err, errBugSetOff)
	}
	return sub(o)
}

// errBugSetOff is why every subcommand stops in a repo that turned its bug
// set off.
var errBugSetOff = errors.New("bug sets are disabled in this repo; set bugSet.enabled to true in " + conf.FileName + ", or remove it, to enable them")

// parse reads the flags; paths in --set and --out are relative to --root.
func parse(name string, args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("fitness-bugs "+name, flag.ContinueOnError)
	flags.StringVar(&o.root, "root", ".", "the repository whose history holds the fixes")
	flags.StringVar(&o.set, "set", "", "the bug set file, which build and mark write and score reads; required, and never committed")
	flags.StringVar(&o.ref, "ref", "", "build: the branch whose first-parent history holds the fixes; origin/main, else HEAD")
	flags.StringVar(&o.fitness, "fitness", "fitness", "score: the fitness binary to score")
	flags.StringVar(&o.label, "label", "", "score: names the fitness version in the result; the binary's hash otherwise")
	flags.StringVar(&o.out, "out", "", "score: the result file to write; required")
	flags.StringVar(&o.test, "test", "", "score: a shell command that runs the fix's tests; Go tests run without one")
	flags.DurationVar(&o.timeout, "timeout", 10*time.Minute, "score: how long one fitness or test run may take")
	flags.IntVar(&o.jobs, "jobs", 4, "score: how many pairs to score at once")
	if err := cmp.Or(flags.Parse(args), needSet(name, &o)); err != nil {
		return o, err
	}
	root, err := filepath.Abs(o.root)
	if err != nil {
		return o, err
	}
	o.root, o.args = root, flags.Args()
	if strings.ContainsRune(o.fitness, filepath.Separator) {
		if o.fitness, err = filepath.Abs(o.fitness); err != nil {
			return o, err
		}
	}
	o.set, o.out = under(root, o.set), under(root, o.out)
	return o, nil
}

// needSet stops a subcommand that was given no bug set file.
func needSet(name string, o *options) error {
	if o.set == "" {
		return fmt.Errorf("%s needs --set=<file>, the bug set file", name)
	}
	return nil
}

// under resolves path against root unless it is absolute or unset.
func under(root, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}
