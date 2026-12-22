// Command fitness-bugs builds a bug set from a repository's merged fix and
// revert PRs and scores a fitness build against it. scripts/bug-set.sh runs
// it; its header lists the subcommands and flags.
//
// `qualify` says whether a repo has enough fixes for a set. `build` pairs
// each fix with the PR that caused it, and `mark` records a person's verdicts.
// `score` runs fitness and the fix's own tests on each verified causing PR.
// `rollup` sums many repos' scores per check without naming them, and
// `publish` shows that sum on a pull request.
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
	repo    string
	set     string
	out     string
	ref     string
	fitness string
	label   string
	test    string
	pr      string
	commit  string
	timeout time.Duration
	// ctx stops score's commands when the user interrupts it.
	ctx  context.Context
	jobs int
	// args are passed to fitness after its own flags, or name the score
	// files of rollup and publish.
	args []string
}

// subcommands maps each name to the code that runs it.
var subcommands = map[string]func(options) error{
	"qualify": qualify,
	"build":   build,
	"mark":    mark,
	"score":   score,
	"rollup":  rollup,
	"publish": publish,
}

// usage names the subcommands.
const usage = "use qualify, build, mark, score, rollup or publish"

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	sub, ok := subcommands[args[0]]
	if !ok {
		return fmt.Errorf("unknown command %q: %s", args[0], usage)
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
	flags.StringVar(&o.repo, "repo", "", "qualify: an owner/name GitHub repository to read instead of --root; publish: the one --pr numbers")
	flags.StringVar(&o.set, "set", "", "build, mark and score: the bug set file; required, and never committed")
	flags.StringVar(&o.ref, "ref", "", "the branch whose first-parent history holds the fixes; origin/main, else HEAD")
	flags.StringVar(&o.fitness, "fitness", "fitness", "score: the fitness binary to score")
	flags.StringVar(&o.label, "label", "", "score: names the fitness version in the result; the binary's hash otherwise")
	flags.StringVar(&o.out, "out", "", "score: the result file to write; required")
	flags.StringVar(&o.test, "test", "", "score: a shell command that runs the fix's tests; Go tests run without one")
	flags.StringVar(&o.pr, "pr", "", "publish: the pull request's link, or its number in --repo; required")
	flags.StringVar(&o.commit, "commit", "", "publish: the full ID of the commit whose fitness build was scored; required")
	flags.DurationVar(&o.timeout, "timeout", 10*time.Minute, "score: how long one fitness or test run may take")
	flags.IntVar(&o.jobs, "jobs", 4, "score: how many pairs to score at once")
	if err := cmp.Or(flags.Parse(args), needSet(name, &o)); err != nil {
		return o, err
	}
	return o.resolve(flags.Args())
}

// resolve makes the paths absolute.
func (o options) resolve(args []string) (options, error) {
	root, err := filepath.Abs(o.root)
	if err != nil {
		return o, err
	}
	o.root, o.args = root, args
	o.set, o.out = under(root, o.set), under(root, o.out)
	o.fitness, err = absProgram(o.fitness)
	return o, err
}

// needsSet names the subcommands that read or write a bug set file.
var needsSet = map[string]bool{"build": true, "mark": true, "score": true}

// needSet stops a subcommand that was given no bug set file.
func needSet(name string, o *options) error {
	if needsSet[name] && o.set == "" {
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

// absProgram makes a program path absolute, since score runs it in other
// folders. A bare name stays for PATH to find.
func absProgram(name string) (string, error) {
	if !strings.ContainsRune(name, filepath.Separator) {
		return name, nil
	}
	return filepath.Abs(name)
}
