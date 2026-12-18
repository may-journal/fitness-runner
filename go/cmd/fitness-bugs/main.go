// Command fitness-bugs builds a bug set from a repository's merged fix and
// revert PRs and scores a fitness build against it. scripts/bug-set.sh runs
// it, and `fitness docs bug-set` documents the files it reads and writes.
//
// `qualify` says whether a repo has enough fixes for a set. `build` pairs
// each fix with the PR that caused it, and `mark` records a person's verdicts.
// `score` runs fitness and the fix's own tests on each verified causing PR.
// `rollup` sums many repos' scores per check without naming them.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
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
	timeout time.Duration
	// ctx stops score's commands when the user interrupts it.
	ctx  context.Context
	jobs int
	// args are passed to fitness after its own flags, or name rollup's
	// score files.
	args []string
}

// subcommands maps each name to the code that runs it.
var subcommands = map[string]func(options) error{
	"qualify": qualify,
	"build":   build,
	"mark":    mark,
	"score":   score,
	"rollup":  rollup,
}

// usage names the subcommands.
const usage = "use qualify, build, mark, score or rollup"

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
	return sub(o)
}

// parse reads the flags; paths in --set and --out are relative to --root.
func parse(name string, args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("fitness-bugs "+name, flag.ContinueOnError)
	flags.StringVar(&o.root, "root", ".", "the repository whose history holds the fixes")
	flags.StringVar(&o.repo, "repo", "", "qualify: an owner/name GitHub repository to read instead of --root")
	flags.StringVar(&o.set, "set", "bugs/bug-set.json", "the bug set file, inside --root")
	flags.StringVar(&o.ref, "ref", "", "the branch whose first-parent history holds the fixes; origin/main, else HEAD")
	flags.StringVar(&o.fitness, "fitness", "fitness", "score: the fitness binary to score")
	flags.StringVar(&o.label, "label", "", "score: names the fitness version in the result; the binary's hash otherwise")
	flags.StringVar(&o.out, "out", "bugs/bug-score.json", "score: the result file, inside --root")
	flags.StringVar(&o.test, "test", "", "score: a shell command that runs the fix's tests; Go tests run without one")
	flags.DurationVar(&o.timeout, "timeout", 10*time.Minute, "score: how long one fitness or test run may take")
	flags.IntVar(&o.jobs, "jobs", 4, "score: how many pairs to score at once")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	return o.resolve(flags.Args())
}

// resolve makes the paths absolute. It keeps the set and score inside their
// repo, so a private repo's bugs never land in another one.
func (o options) resolve(args []string) (options, error) {
	root, err := filepath.Abs(o.root)
	if err != nil {
		return o, err
	}
	o.root, o.args = root, args
	o.set, o.out = under(root, o.set), under(root, o.out)
	if !inside(root, o.set) || !inside(root, o.out) {
		return o, fmt.Errorf("--set and --out must stay inside %s, the repo whose bugs they hold", root)
	}
	o.fitness, err = absProgram(o.fitness)
	return o, err
}

// under resolves path against root unless it is absolute.
func under(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}

// inside reports whether path is within root.
func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// absProgram makes a program path absolute, since score runs it in other
// folders. A bare name stays for PATH to find.
func absProgram(name string) (string, error) {
	if !strings.ContainsRune(name, filepath.Separator) {
		return name, nil
	}
	return filepath.Abs(name)
}
