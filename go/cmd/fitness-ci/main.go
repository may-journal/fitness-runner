// Command fitness-ci runs the steps of this repo's workflows and shared
// actions, one subcommand per step job.
//
// A job builds it once into bin/, and each step calls `fitness-ci <name>`
// on one line, so the logic is typed and shared. No step runs a shell script.
// The subcommands share the helpers in go/pkg/actions, and requirement 0008.7
// runs each one the way its workflow does.
//
// # This repo's jobs
//
// A job builds it from the checkout with `make fitness-ci` into bin/, which
// git ignores, and calls `bin/fitness-ci <subcommand>`. The setup-go-cache
// action runs that build and puts bin/ on PATH, so the shared actions a job
// uses find it too.
//
// Jobs that pass setup-go-cache no cache family build cold in seconds. The
// others restore ~/.cache/go-build under a key naming the family, platform,
// Go version and a hash of go/. A miss falls back only to that family,
// platform and Go version. Pull requests restore main's caches but never save
// them, so they cannot evict main's under the 10 GB limit.
//
// Each started job bills at least a minute, so jobs skip events that cannot
// change their result. Hosted Fitness jobs run on ubuntu-24.04-arm, which
// bills less than x64 Linux. The bundle, SwiftLint, Node and the JDK all ship
// arm64 builds. Only the release and distribution matrices keep an x64 leg.
//
// # Other repos
//
// Repos that use the actions need no Go. fitness-ci ships in the release
// bundle beside fitness, so a job that installed fitness already has it on
// PATH. The fitness-ci action runs a subcommand, installing the bundle first
// in a job that has none. Until a release holds the program, the action
// builds it from its own checkout.
//
// The root action.yml downloads the installer with `gh release download`,
// before any fitness is installed. The installer checks the bundle against
// the hashes it holds, and a major action ref against its own version.
//
// # Subcommands
//
// `fitness-ci help` lists every subcommand, what it does and the step outputs
// it writes. A subcommand reads its inputs from the step's environment and
// writes outputs, environment and the job summary through the files Actions
// names. Release logic stays in fitness-release, which the release steps
// here run.
//
// # auto-merge
//
// auto-merge.yml lives in this public repo because public repos cannot run a
// private repo's workflows. The org ruleset runs it in every repo. Its job
// runs only for an open, ready PR without auto-merge. A reopen always runs
// it, since closing a PR turns auto-merge off.
//
// GitHub has no auto-merge for a stacked PR. Once every PR in a native stack
// is approved, green and mergeable, the auto-merge step merges the top PR
// asynchronously. That lands the PRs below it. A stack approved before its
// checks pass waits for the next approval or push.
//
// The step never pushes, rebases or bypasses rules, so it never dismisses an
// approval. It therefore cannot merge a branch chain, a PR based on another
// PR's branch with no stack. Such a PR gets one comment saying why.
//
// # release-approve
//
// release-approve.yml lets a machine user approve a green Release Please PR,
// since an author cannot approve its own. The PR must be open, ready and by
// the automation App. It may change only CHANGELOG.md, version.txt and
// .release-please-manifest.json, counting both paths of a rename. Every other
// check must pass or skip within 19 tries 30 seconds apart.
//
// With kind dependency, it approves a build(deps) PR touching only
// package.json and package-lock.json. Against the merge base, package.json
// may change only existing devDependencies, and the lockfile only dev
// packages. Each moved version keeps its major number, or its minor below
// 1.0, so runtime and major bumps stay with a person.
//
// A repo opts in with a caller like this one:
//
//	on:
//	  pull_request:
//	    types: [opened, reopened, synchronize, ready_for_review]
//	jobs:
//	  approve:
//	    if: ${{ startsWith(github.event.pull_request.title, 'build(deps)') }}
//	    permissions:
//	      contents: read
//	      pull-requests: read
//	      checks: read
//	      statuses: read
//	    uses: may-journal/fitness-runner/.github/workflows/release-approve.yml@v1
//	    with:
//	      pr: ${{ github.event.pull_request.number }}
//	      kind: dependency
//	    secrets: inherit
//
// # release-please
//
// Org repos that release call release-please-reusable.yml on pushes to main.
// It mints the automation App token, since GitHub starts no workflows from
// GITHUB_TOKEN changes. Its shaping, linking and reopen steps skip when no
// release PR stays open. This repo releases through its own CI and Release
// workflows instead.
package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/actions"
)

// subcommand is one step job: what it does, the step outputs it writes, and
// the code that runs it.
type subcommand struct {
	summary string
	outputs []string
	run     func(step actions.Step, args []string) error
}

// commands are every step job, by the name a workflow calls.
var commands = map[string]subcommand{}

// register adds a subcommand; each file registers the ones it holds.
func register(name, summary string, outputs []string, run func(actions.Step, []string) error) {
	commands[name] = subcommand{summary, outputs, run}
}

func main() {
	os.Exit(command(os.Args[1:]))
}

// command runs the subcommand args name and returns the exit code. The
// fitness-ci action passes the subcommand and its arguments as one word,
// which this splits.
func command(args []string) int {
	if len(args) == 1 {
		args = strings.Fields(args[0])
	}
	if len(args) == 0 {
		fmt.Print(usage())
		return 2
	}
	if slices.Contains([]string{"help", "-h", "--help"}, args[0]) {
		fmt.Print(usage())
		return 0
	}
	sub, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(os.Stderr, "fitness-ci: unknown subcommand %q\n%s", args[0], usage())
		return 2
	}
	return exitCode(args[0], sub.run(actions.Step{Outputs: sub.outputs}, args[1:]))
}

// exitCode is the code a subcommand that returned err exits with, printing
// err unless the step already said why it failed.
func exitCode(name string, err error) int {
	var cli *actions.CLIError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, actions.Failed):
		return 1
	case errors.As(err, &cli):
		// A program the step ran already printed why it failed.
		return max(cli.Code, 1)
	}
	fmt.Fprintf(os.Stderr, "fitness-ci %s: %v\n", name, err)
	return 1
}

// usage lists every subcommand with the outputs it writes and what it does.
func usage() string {
	var b strings.Builder
	b.WriteString("Usage: fitness-ci <subcommand> [args]\n\n")
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		b.WriteString(usageLine(name, commands[name]))
	}
	return b.String()
}

// usageLine is one subcommand's entry in the usage.
func usageLine(name string, sub subcommand) string {
	if len(sub.outputs) > 0 {
		name += " (outputs: " + strings.Join(sub.outputs, ", ") + ")"
	}
	return "  " + name + "\n      " + sub.summary + "\n"
}

// env reads the environment variable name.
func env(name string) string { return os.Getenv(name) }

// firstError runs each step in order and returns the first error.
func firstError(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
