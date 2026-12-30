// Command fitness runs a repo's fitness checks. Each decides
// whether it applies, so any repo runs the same suite with no config.
//
// Whoever makes a mistake, a person or an AI, hears about it the moment they
// make it. Each rule is a check: a small static Go binary,
// fitness-check-<name>, that passes or fails the code deterministically. This
// runner starts them all at once, from git hooks, CI and AI agent sessions.
//
// A check ends passed, failed, info or skipped, and info never fails a run.
// With files staged, a run judges only those files. The pre-push hook passes a
// feature push only when its PR closes an approved Plan or Bug.
//
// A PR's status comes from GitHub alone, which the router writes on one page
// and in one comment.
//
// Where a repo lists agentAccounts, an agent comments on a PR only to answer a
// person. Lasting facts go in the PR body, and answers to a review on its thread.
//
// It exits 0 when every check passed or a command succeeded. It exits 1 when a
// check found problems or the run could not start. It exits 2 when a command
// got arguments it does not take or an unknown name.
//
// Consumers need only the binaries: no runtime, no dependencies and no build
// step.
//
// # Install
//
// A consumer who builds from source installs fitness, the installer and the
// release tools into $HOME/go/bin, and upgrades by running it again:
//
//	go install github.com/may-journal/fitness-runner/go/cmd/...@v1
//
// A consumer without Go downloads the compiled fitness-install from the
// releases page. It fetches and verifies the full bundle, and no shell
// installer ships. A contributor builds every command from a clone, with Go as
// the only build requirement:
//
//	cd go && mkdir -p bin && go build -o bin ./cmd/...
//
// The runner judges local-branch itself. It fetches each other check a repo
// pins from fitness-checks the first time a run needs it.
//
// # Usage
//
// `fitness llms` prints one page that explains the whole CLI, which each
// release attaches as llms.txt, and `fitness --help` prints its command list. On a terminal, a long
// run names each running check with its elapsed time and limit every five
// seconds. Off a terminal, it names a check once at half its limit.
//
// The summary then names the slowest checks with their times. The last check
// running streams its output live.
//
// # Per-repo pieces
//
// A repo runs every check, since each check skips itself when its language,
// tool or config is absent. Go repos get go vet, go test and gofmt this way.
// A .fitnessrc.json names only exceptions:
//
//	{
//	  "planApprovers": ["your-login"]
//	}
//
// Repo-specific build or tests go in an executable .githooks/pre-commit.local.
// A push runs .githooks/pre-push.local the same way, on the checked-out tree,
// unless it only deletes branches. Past the 450s test total its process group
// is stopped and the commit or push is refused. The hooks give each git call
// they make ten seconds.
//
// # Git hooks
//
// No hook runs the full scan a pull request adds, so a red main never
// blocks a commit or a push. `fitness --all` runs that scan locally.
//
// # Which checks run
//
// A name on the command line runs only that check. Otherwise every installed
// check runs, less those pkg/lang/ignores leaves out and those an external
// policy's checks or disabledChecks keys leave out. Under org policy each
// check runs, so a repo fixes its findings instead.
//
// A name resolves to the repo's own check first, then local-branch, then an
// installed fitness-check-<name>. The runner looks for that in
// FITNESS_CHECKS_DIR, beside itself and on PATH. A check that is not
// installed fails the run with its install command.
//
// requiredChecks and --require name checks that must judge. One that cannot
// then fails the run, where any other shows info. Naming a check the run
// leaves out fails the setup.
//
// # How a run ends
//
// Every check starts at once: first those that wait on GitHub, then the test
// runners, then the rest. The fast checks share one 60s total and the test
// runners one 450s total. Past a total the run stops that stage's checks and
// names the slowest.
//
// Every run judges afresh, so no verdict outlives it. A result marked reused
// or cached fails, as does one with no process start and end.
//
// `fitness --format=json` prints each check's findings for an agent. With
// --json=<file> the run writes each check's time, span and tool calls, which
// `fitness perf` prints and `fitness boxes` draws.
//
// # Pull requests
//
// A pull request run takes two stages. The first judges the changed files, and
// the second scans every file and lists what it finds in unchanged ones. A
// repo too large for that sets scopedPullRequests, which skips the second.
//
// A named check, --dir or a diff git cannot compute keeps one stage, so check
// out with fetch-depth 0.
//
// # Stability
//
// Inside one major version, such as v1, an upgrade never breaks what a user or
// a check relies on. The v1 tag moves to each new 1.x release, so a workflow
// that names @v1 takes every release at once. These break only in a new major
// version:
//
//   - the commands and the flags each one takes
//   - the exit codes 0, 1 and 2
//   - the keys of .fitnessrc.json, as `fitness config schema` prints them
//   - the check protocol and the result format, which package checkkit
//     documents
//   - the exported names of package checkkit
//
// A minor release may add a command, a flag, a key, an exit code for a new
// case or an optional field. A reader of the JSON ignores a field it does not
// know. The protocol carries a number, now 1, and only a major version raises
// it.
//
// Any release may change these:
//
//   - what a check judges, so a new or stricter check can turn a repo red
//   - messages and other text meant for people
//   - the time totals of the stages
//   - every package under go/pkg but checkkit, which fitness-checks moves with
//
// A deprecated command, flag, config key or value keeps working, with a warning,
// until the next major version. Only a major version removes it. Today that is
// the profile name house, which now reads local.
//
// A deprecated name in checkkit carries a Deprecated comment and keeps working
// as long. Today those are the Scope constants, ProfileHouse, and the Scope and
// Blob fields of Describe. The changelog names each deprecation and each removal.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/internal/metadata"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/comments"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/lang"
	"github.com/may-journal/fitness-runner/go/pkg/lang/langs"
	"github.com/may-journal/fitness-runner/go/pkg/par"
	"github.com/may-journal/fitness-runner/go/pkg/render"
	"github.com/may-journal/fitness-runner/go/pkg/walkfs"
)

// allChecks is the org default and the catalog for explicit external lists.
// It holds every built-in or installed check minus ignored ones, set by main
// only when running as the runner.
var (
	allChecks  []string
	installErr error
)

// installedPrograms are the installed fitness-check-<name> programs, as
// checkkit.Discover finds them. main sets it at start, for the runner and for
// the GitHub judgments local-branch runs.
var installedPrograms map[string]string

// noBuiltinsFlag turns local-branch, the engine's own check, off, so a run
// uses only installed checks; it comes first.
//
//fitness:usage --no-builtins [args]
const noBuiltinsFlag = "--no-builtins"

// noBuiltins is set when the command line starts with noBuiltinsFlag. A
// flag, unlike a variable, never reaches the git hooks a run starts.
var noBuiltins bool

// builtinsOff reports whether noBuiltinsFlag turns the built-in checks off.
func builtinsOff() bool {
	return noBuiltins
}

// withoutNoBuiltins drops a leading noBuiltinsFlag from args and reports
// whether it was there.
func withoutNoBuiltins(args []string) ([]string, bool) {
	if len(args) > 0 && args[0] == noBuiltinsFlag {
		return args[1:], true
	}
	return args, false
}

// catalog lists the default checks, or the error that leaves it empty.
func catalog() ([]string, error) {
	names := catalogNames()
	if len(names) == 0 {
		return nil, emptyCatalog()
	}
	ordered := lang.Catalog(names, langs.All)
	if builtinsOff() {
		// The language modules list their checks whether installed or not.
		ordered = slices.DeleteFunc(ordered, func(name string) bool { return installedPrograms[name] == "" })
	}
	return ordered, nil
}

// catalogNames lists local-branch, unless noBuiltinsFlag turns it off, and
// each installed check of another name or one that failed to fetch, sorted.
func catalogNames() []string {
	var names []string
	if !builtinsOff() {
		names = []string{localBranch}
	}
	for name := range installedPrograms {
		if builtinsOff() || name != localBranch {
			names = append(names, name)
		}
	}
	names = append(names, slices.Collect(maps.Keys(fetchFailures))...)
	slices.Sort(names)
	return slices.Compact(names)
}

// emptyCatalog says why a run found no check at all, which only happens
// when noBuiltinsFlag turns local-branch off.
func emptyCatalog() error {
	return fmt.Errorf("no check is installed, and %s turns the built-in checks off; install each check the repo selects", noBuiltinsFlag)
}

// resolved is one runnable check: its program and describe metadata.
type resolved struct {
	name string
	prog checkkit.Program
	desc checkkit.Describe
	// describeErr says why --describe gave no metadata; the check still
	// runs with defaults and its row carries this as info.
	describeErr string
	// needs says why this fitness is too old for the check's minFitness,
	// which stops a run before any check starts.
	needs string
	// required makes the check's internal error fail the run, as
	// requiredChecks or --require asked.
	required bool
}

// outcome is one finished check, in dispatch order.
type outcome struct {
	res checkkit.Result
	ms  int64
	// stderr holds what the check wrote there, which may have streamed live.
	stderr *stream
	// timedOut marks a check stopped at its stage's total, and crashed says
	// how a check with no result ended.
	// exit is its protocol code, and startErr says why it could not start.
	timedOut bool
	// cut marks a check the run's deadline stopped or never let start.
	cut bool
	// neverStarted marks a check its stage's total, or the run's deadline
	// when cut is set too, ran out before.
	neverStarted bool
	// started and ended are when the check's process started and finished.
	started, ended time.Time
	// cpu is the processor time the check's process and its waited-on
	// children spent.
	cpu time.Duration
	// reused and cached say the check's result claims it judged nothing in
	// this run.
	reused, cached bool
	crashed        string
	exit           int
	startErr       string
}

//go:generate go run ../fitness-release checks --root ../../..

// main runs a built-in check when started under its fitness-check-<name>
// program name, and is the runner otherwise. Either way the GitHub judgments
// find each check they run among the installed ones.
func main() {
	installedPrograms = checkkit.Discover()
	metadata.RepoChecks.Find, metadata.RepoChecks.Reaches = findCheckBinary, reachesDocument
	if name, ok := strings.CutPrefix(filepath.Base(os.Args[0]), checkkit.BinPrefix); ok {
		os.Exit(runBuiltin(name, os.Args[1:]))
	}
	args, off := withoutNoBuiltins(os.Args[1:])
	noBuiltins = off
	distribution.ReadOrgPolicies(os.Stderr)
	loadChecks(args)
	os.Exit(dispatch(args))
}

// loadChecks readies the checks a command line needs. It installs named
// bundles, fetches missing checks and runs linked ones from their bundle.
func loadChecks(args []string) {
	loadBundles(args)
	fetchMissingChecks(args)
	adoptLinkedChecks()
	pruneCache(args)
	allChecks, installErr = catalog()
}

// localBranch is the one check the engine runs itself. Its package declares
// its describe metadata, and metadata.LocalBranch judges it, so neither the
// engine's judgment nor the check imports the other.
const localBranch = "local-branch"

// runBuiltin runs local-branch with args as its own program would, under
// the check's describe metadata and with the engine's judgment. The check
// exits the process itself.
func runBuiltin(name string, args []string) int {
	if name != localBranch {
		fmt.Fprintf(os.Stderr, "fitness: no built-in check %s; `fitness check --list` names it\n", name)
		return 2
	}
	checkkit.Document(firstSentence(localBranchDoc()))
	desc, described := checkkit.DescribeOf(localBranchMain)
	if !described {
		fmt.Fprintf(os.Stderr, "fitness: built-in check %s gave no describe metadata for the engine's judgment; reinstall fitness\n", name)
		return 2
	}
	os.Args = append([]string{checkkit.BinPrefix + name}, args...)
	checkkit.Main(checkkit.Check{Describe: desc, Run: metadata.LocalBranch})
	return 0
}

// runCheckCommand handles `fitness check <name> [args]`, and `fitness check
// --list`, which prints every built-in check name, one per line. A name no
// built-in check has, such as a repo's own check, runs as `fitness <name>`
// runs it, alone, with its result row.
func runCheckCommand(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "fitness check: name a check, or pass --list")
		return 2
	}
	if args[0] == "--list" {
		return listCheckNames()
	}
	if args[0] != localBranch || builtinsOff() {
		return run(args)
	}
	return runBuiltin(args[0], args[1:])
}

// listCheckNames prints local-branch, or each installed check one per line
// when noBuiltinsFlag turns the built-ins off.
func listCheckNames() int {
	names := []string{localBranch}
	if builtinsOff() {
		names = slices.Sorted(maps.Keys(installedPrograms))
	}
	for _, name := range names {
		fmt.Println(name)
	}
	return 0
}

// dispatch routes help and the subcommands (`init`, `hook <name>`,
// `pr-check`, `issue-check`, `plan-check`, `close-check`, `dupe-check`, `comment-check`, `status`, `boxes`, `strip-front-matter`, `comments`, `check`, `list`, `explain`, `docs`) first.
func dispatch(args []string) int {
	if isHelp(args) {
		return printUsage()
	}
	return route(args)
}

// isHelp reports whether the first argument asks for usage.
func isHelp(args []string) bool {
	return len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h")
}

// subcommands maps each subcommand name to its handler, which gets the
// arguments after the name. init fills it, since a handler runs checks that
// look the names up.
var subcommands map[string]func(args []string) int

func init() {
	// Each entry's comment is its line in `fitness --help` and the llms
	// page: a usage directive per form, then what it does. `go generate`
	// reads them, and fails on an entry without one.
	subcommands = map[string]func(args []string) int{
		// Prints a page that teaches an AI the whole CLI.
		//fitness:usage llms
		"llms": runLLMs,
		// Names every check with its summary, scope, stage, profile, and
		// whether this repo enables it.
		//fitness:usage list [--json]
		"list": runList,
		// Builds a Go module's check programs into one bundle archive per
		// platform, each holding one program and the index of its checks.
		//fitness:usage bundle --version=<v1.2.3> [--module=.] [--checks=<glob>] [--out=dist] [--platform=<os-arch>]
		"bundle": runBundle,
		// Lists the repo's own checks and which ones every repo could use.
		// Named, one goes to your fork and opens a Plan and a draft pull request.
		//fitness:usage share [--try=<folder>] [--json]
		//fitness:usage share <check> [--try=<folder>] [--dry-run] [--yes]
		"share": runShare,
		// Prints each check the repo installs with its version pin, as
		// checkVersions in .fitnessrc.json sets them.
		//fitness:usage check-versions
		"check-versions": runCheckVersions,
		// Downloads and verifies every check the repo pins, at every pinned
		// version, so later runs and CI caches need no network.
		//fitness:usage prefetch
		"prefetch": runPrefetch,
		// Prints why a check exists, what it judges, and the config keys it
		// reads.
		//fitness:usage explain <check> [--json]
		"explain": runExplain,
		// Lists the guide topics, or prints one, from the doc comments of the
		// settings and commands it covers.
		//fitness:usage docs [topic]
		"docs": runDocs,
		// Prints each check the engine runs itself, one per line, or runs
		// one check by name, installed or the repo's own.
		//fitness:usage check --list
		//fitness:usage check <name> [args]
		"check": runCheckCommand,
		// Shows the resolved settings and each check's state, or prints a JSON
		// Schema for the config file.
		//fitness:usage config [--json] [--policy=..] [--checks=..]
		//fitness:usage config schema
		"config": runConfig,
		// Installs the shared git hooks into this repo.
		//fitness:usage init
		"init": runInit,
		// Runs a git hook: commit-msg, pre-commit, or pre-push.
		//fitness:usage hook <name>
		"hook": runHookArgs,
		// Draws a --json report as an HTML box diagram.
		//fitness:usage boxes <report.json> <page.html>
		"boxes": runBoxes,
		// Draws a check's findings over each flagged file, before and after
		// its --fix, as an HTML page, and prints its path.
		//fitness:usage view <check> [--out <file>]
		"view": runView,
		// Prints each check's duration from a --json report, slowest first.
		//fitness:usage perf <report.json>
		"perf": runPerf,
		// Deletes the fitness keys from tracked Markdown files' front matter, and
		// any block they leave empty.
		//fitness:usage strip-front-matter
		"strip-front-matter": runStripFrontMatter,
		// Moves each ADR file into an `ADR` issue and points its links there.
		// A dry run prints the plan and changes nothing.
		//fitness:usage adr-migrate [--dry-run] [--repo=owner/name] [--branch=main]
		"adr-migrate": runADRMigrate,
		// Prints each code comment block of the tracked files, or of those
		// under the named paths, with its line, language and kind.
		//fitness:usage comments [path...]
		"comments": runComments,
		// Judges this branch's PR and the issues it closes locally, posting
		// nothing.
		//fitness:usage branch-check
		"branch-check": func(args []string) int { return run(append([]string{"local-branch"}, args...)) },
		// Judges pull request titles and descriptions, in GitHub Actions.
		//fitness:usage pr-check
		"pr-check": func([]string) int { return runGH("pr-check") },
		// Completes a Dependabot pull request so pr-check judges it like a person's, in GitHub Actions.
		//fitness:usage dependabot-pr
		"dependabot-pr": func([]string) int { return runDependabotPR() },
		// Judges an issue by its kind label and comments the result, in GitHub
		// Actions.
		//fitness:usage issue-check
		"issue-check": func([]string) int { return runGH("issue-check") },
		// Judges Plan issues only, as issue-check does, in GitHub Actions.
		//fitness:usage plan-check
		"plan-check": func([]string) int { return runGH("plan-check") },
		// Reopens an issue closed with unchecked items, or closes the parent it finishes, in GitHub Actions.
		//fitness:usage close-check
		"close-check": func([]string) int { return runGH("close-check") },
		// Notes when a new issue resembles an older one, in GitHub Actions.
		//fitness:usage dupe-check
		"dupe-check": func([]string) int { return runGH("dupe-check") },
		// Judges a drafted comment, where - or no text reads stdin, or judges
		// issue and PR comments and reply, in GitHub Actions.
		//fitness:usage comment-check --blob <text>
		//fitness:usage comment-check
		"comment-check": runCommentCheck,
		// Judges what a Claude Code hook event on stdin names. That is an
		// edited file, a gh body before it posts, or the changed files at a stop.
		//fitness:usage claude-hook
		"claude-hook": runClaudeHook,
		// Prints what each check's blocks cost in tokens, time and any priced
		// dollars, from the Claude hook log's last hookLog.costDays or --days.
		//fitness:usage hook-cost [--days=<n>] [--json]
		"hook-cost": runHookCost,
	}
}

// route dispatches the subcommands, defaulting to the check runner.
func route(args []string) int {
	if len(args) > 0 {
		if handler, ok := subcommands[args[0]]; ok {
			return handler(args[1:])
		}
	}
	return budgeted(args)
}

// runHookArgs runs `fitness hook <name> [args]`; a bare `hook` with no name
// falls through to the check runner, as before.
func runHookArgs(args []string) int {
	if len(args) == 0 {
		return run([]string{"hook"})
	}
	return runHook(args[0], args[1:])
}

// run runs the full suite, or with a check name only that check, passing it
// the arguments after its name.
//
//fitness:usage
//fitness:usage <check> [args]
func run(argv []string) int {
	return runResult(argv).code
}

// runResult is run's outcome, whose err says the run never set up.
func runResult(argv []string) stageResult {
	argv, err := ready(argv)
	if err != nil {
		report.Error("fitness setup", err)
		return stageResult{code: 1, err: err}
	}
	if hasBlobFlag(argv) {
		return runBlob(argv)
	}
	return runSuite(argv)
}

// runSuite runs the checks argv names on the repo's files, once ready took
// the output format, and returns what the run found.
func runSuite(argv []string) stageResult {
	s, rest, err := runSetup(argv)
	if err != nil {
		return setupFailed(err)
	}
	return runSelected(s, rest)
}

// setupFailed reports err as a setup error and returns the failed run.
func setupFailed(err error) stageResult {
	report.Error("fitness setup", err)
	return stageResult{code: 1, err: err}
}

// runSelected selects the checks argv names and runs them with the run's
// environment. A failure to select them or to read git ends the run as a
// setup error after the setup's cleanup.
func runSelected(s setup, argv []string) stageResult {
	startGitReads(s.root, argv)
	checks, passthrough, err := selectedChecks(s.root, argv)
	var env []string
	if err == nil {
		env, passthrough, err = singleCheckArgs(s.root, checks, passthrough, hasAllFlag(argv), s.scope)
	}
	if err != nil {
		s.cleanup()
		return setupFailed(err)
	}
	if changed := pullRequestChanges(s, argv, env); len(changed) > 0 {
		return runStages(s, checks, env, changed)
	}
	return runStage(s.root, s.perfPath, checks, passthrough, env, s.cleanup, &runTotals{}, true)
}

// startGitReads starts the git reads every run opens with, beside the
// selection of its checks. A run of the whole suite also lists the tracked
// files.
func startGitReads(root string, argv []string) {
	gitx.Repo(root).Ahead(gitx.OpeningCalls()...)
	if spec, _ := parseArgv(argv); spec == "" && trackedAhead == nil {
		trackedAhead = walkfs.PrepareTracked(root)
	}
}

// trackedAhead shares the tracked-file list a suite run lists while it
// selects its checks, or is nil once a stage took it.
var trackedAhead func() (walkfs.Shared, error)

// takeTracked shares the list startGitReads started, or lists the tracked
// files now when it started none.
func takeTracked(root string) (walkfs.Shared, error) {
	if started := trackedAhead; started != nil {
		trackedAhead = nil
		return started()
	}
	return walkfs.ShareTracked(root)
}

// runChecks runs checks in one pool with env and passthrough, prints the
// summary table, writes any `--json` report, and returns the exit code.
// cleanup removes the caller's shared files when the run ends.
func runChecks(root, perfPath string, checks []resolved, passthrough, env []string, cleanup func()) int {
	return runStage(root, perfPath, checks, passthrough, env, cleanup, &runTotals{}, true).code
}

// stageResult is what one pass over the checks found: the exit code, the
// table rows, each row's findings, and each check's cost. err is why a run
// could not set up.
type stageResult struct {
	code  int
	perf  perfReport
	rows  []render.Row
	found [][]checkkit.Finding
	err   error
}

// runStage runs checks as runChecks says, inside clock's totals, and
// returns what it found. Any JSON the run asks for prints for its last
// stage, or a failed earlier one.
func runStage(root, perfPath string, checks []resolved, passthrough, env []string, cleanup func(), clock *runTotals, last bool) stageResult {
	checks, tracked, err := prepareRun(root, checks, cleanup)
	if err != nil {
		return setupFailed(err)
	}
	all := checks
	checks, skipped := applicable(root, checks, env, tracked.Paths)
	checks, failedFetches := withoutFailedFetches(checks)
	tracked, env = withViews(root, checks, env, tracked)
	tracked, env = withTestScan(root, checks, env, tracked)
	defer tracked.Remove()
	defer stopOnInterrupt(tracked.Remove)()
	hint := scopeHint(env, tracked.Files)
	env = append(append(env, tracked.Env...), lateNetworkEnv(checks)...)

	start := time.Now()
	fmt.Fprintln(os.Stderr, "Running checks:")
	outcomes := runPool(root, checks, passthrough, env, clock.start(start))
	clock.spend(start, checks, outcomes)

	rows, totals := summarize(checks, outcomes, hint)
	totals.Ms = time.Since(start).Milliseconds()
	perf := perfFor(wantsPerf(perfPath), start, checks, outcomes, rows, totals.Ms)
	rows, totals = proven(rows, totals, &perf)
	breach := breachLine(checks, outcomes, rows)
	found := allFindings(checks, outcomes, rows)
	recordFindings(&perf, found)
	rows, found = withSkipped(all, rows, found, leftOut{skipped: skipped, failedFetches: failedFetches}, &totals)
	printSummary(rows, totals, breach)
	skipped.list(humanOut(totals))
	listSkipped(humanOut(totals), judgedNone, judgingNone(rows))
	if last || totals.Failure > 0 {
		printJSON(rows, found, totals)
	}
	code := finish(rows, found, perf, totals)
	return stageResult{code: withPerfReport(perfPath, perf, code), perf: perf, rows: rows, found: found}
}

// prepareRun drops the checks a commit leaves out and shares the
// tracked-file list, whose Remove deletes it and the caller's files. A
// stalled git call runs cleanup and returns why.
func prepareRun(root string, checks []resolved, cleanup func()) (kept []resolved, tracked walkfs.Shared, err error) {
	kept, err = commitChecks(checks)
	if err == nil {
		tracked, err = shareTrackedFiles(root, kept)
	}
	if err != nil {
		cleanup()
		return nil, walkfs.Shared{}, err
	}
	removeTracked := tracked.Remove
	tracked.Remove = func() {
		removeTracked()
		cleanup()
	}
	return kept, tracked, nil
}

// scopeHint is the line a timed-out row adds on an unscoped run, giving the
// tracked file count and how to judge fewer. A scoped run adds none.
func scopeHint(env []string, files int) string {
	if slices.ContainsFunc(env, scopes) {
		return ""
	}
	if files > 0 {
		return fmt.Sprintf("Hint: the repo tracks %d files; %s", files, scopeAdvice)
	}
	return "Hint: " + scopeAdvice
}

// scopeAdvice says how to judge fewer files than the whole repo.
const scopeAdvice = "scope the run with fitness --dir=<folder>, or commit to check only the staged files"

// scopes reports whether an env entry scopes the run to fewer files.
func scopes(entry string) bool {
	return strings.HasPrefix(entry, changedFilesEnv+"=") || strings.HasPrefix(entry, checkkit.ScopeFileEnv+"=")
}

// setup is what a run reads from argv before it selects checks.
type setup struct {
	root, perfPath string
	// scope is the `--dir` folder's env entry, and cleanup removes its file.
	scope   []string
	cleanup func()
}

// runSetup finds the repo root and takes the scope flags and the `--json`
// report path out of argv, returning the rest. The
// scoped files are shared once here, so the caller removes them with the
// setup's cleanup.
func runSetup(argv []string) (s setup, rest []string, err error) {
	s.root, err = os.Getwd()
	if err != nil {
		return s, nil, err
	}
	s.perfPath, rest, err = jsonPath(argv)
	if err != nil {
		return s, nil, err
	}
	only, rest, err := runScope(s.root, rest)
	if err != nil {
		return s, nil, err
	}
	s.scope, s.cleanup, err = shareScope(only)
	return s, rest, err
}

// withPerfReport writes the `--json` report when asked. A report that cannot
// be written fails the run.
func withPerfReport(path string, perf perfReport, code int) int {
	if path == "" {
		return code
	}
	if err := writePerfReport(path, perf); err != nil {
		report.Error("fitness --json", err)
		return 1
	}
	return code
}

// warnConfig prints the config's warnings on the first load that has any,
// since one run loads its config several times.
var warnConfig sync.Once

// loadConfig loads the repo config and warns of each deprecated name in it.
func loadConfig(root string) (*conf.Config, error) {
	cfg, err := conf.Load(root)
	if len(cfg.Warnings()) == 0 {
		return cfg, err
	}
	warnConfig.Do(func() {
		for _, warning := range cfg.Warnings() {
			fmt.Fprintln(os.Stderr, "fitness: warning: "+warning)
		}
	})
	return cfg, err
}

// prepareChecks resolves the check list, turning an empty resolution into
// the Unknown-check error the CLI renders.
func prepareChecks(cfg *conf.Config, spec string) ([]resolved, error) {
	checks, err := resolveChecks(spec)
	if err != nil {
		return nil, err
	}
	if len(checks) == 0 {
		return nil, unknownCheck(spec)
	}
	return checks, nil
}

// unknownCheck says that spec names no check here. A check name that is not
// installed gets its install command, since fitness-checks may release it.
func unknownCheck(spec string) error {
	if spec == "" {
		return errors.New("Unknown check: (none)")
	}
	if checkName.MatchString(spec) {
		return fmt.Errorf("Unknown check: %s is not installed; install it: %s", spec, installCommand(spec))
	}
	return errors.New("Unknown check: " + spec)
}

// singleCheckArgs builds the check env and forwarded args. Passthrough and
// context-inline apply only to a single-check run: multi-check runs drop
// passthrough entirely.
func singleCheckArgs(root string, checks []resolved, passthrough []string, all bool, scope []string) (env, remaining []string, err error) {
	env, err = contextEnv(root, checks, all, scope, "")
	if err != nil || len(checks) != 1 {
		return env, nil, err
	}
	arg := checks[0].desc.ContextInlineArg
	if arg == "" {
		return env, passthrough, nil
	}
	value, remaining, found := extractInline(passthrough, arg)
	if found {
		env = append(env, "FITNESS_CTX_MESSAGE="+value)
	}
	return env, remaining, nil
}

// summarize converts outcomes to table rows, printing each check's stderr
// that did not stream live, in dispatch order, and tallies the totals-line
// inputs. A timed-out row ends with hint, when set.
func summarize(checks []resolved, outcomes []outcome, hint string) ([]render.Row, render.Totals) {
	rows := make([]render.Row, len(checks))
	var totals render.Totals
	for i, c := range checks {
		outcomes[i].stderr.replay()
		rows[i] = rowFor(c, outcomes[i], hint)
		totals.Add(rows[i])
	}
	return rows, totals
}

// rowFor builds one outcome's row. A stop at a stage's total fails with
// hint, and a check that never judged becomes an info row.
func rowFor(c resolved, o outcome, hint string) render.Row {
	row := render.Row{Name: c.name, Ok: o.res.Ok, FilesChecked: o.res.FilesChecked, Ms: o.ms, Errors: o.res.Errors, Info: o.res.Info}
	if o.cut {
		row = notRunRow(c, o, cutNote)
	} else if o.neverStarted {
		row = notRunRow(c, o, neverStartedNote(c))
	} else if o.timedOut {
		row = render.Row{Name: c.name, FilesChecked: -1, Ms: o.ms, Errors: timedOutErrors(c, o, hint)}
	} else if note, internal := internalNote(o); internal {
		row = internalRow(c, o, note)
	}
	row.Info = appendNote(row.Info, c.describeErr)
	return promptRow(idleRow(row, o), o, c.required)
}

// idleRow shows a clean pass that judged no file as skipped. A row with
// notes keeps them.
func idleRow(row render.Row, o outcome) render.Row {
	if inertOutcome(o) && !row.IsInfo() {
		row.FilesChecked, row.Skipped = -1, judgedNone
	}
	return row
}

// notRunRow is the row of a check a deadline stopped or never let start. It
// is info with note, or a failure naming it for a required check.
func notRunRow(c resolved, o outcome, note string) render.Row {
	if c.required {
		return render.Row{Name: c.name, FilesChecked: -1, Ms: o.ms, Errors: []string{"required check could not judge, so the run fails: " + note}}
	}
	return render.Row{Name: c.name, Ok: true, FilesChecked: -1, Ms: o.ms, Info: []string{note}}
}

// internalRow is the row of a check that could not judge: info, or a
// failure when the check is required.
func internalRow(c resolved, o outcome, note string) render.Row {
	notes := appendNote(o.res.Info, note)
	if c.required {
		return render.Row{Name: c.name, FilesChecked: -1, Ms: o.ms, Errors: append([]string{"required check could not judge, so the run fails"}, notes...)}
	}
	return render.Row{Name: c.name, Ok: true, FilesChecked: -1, Ms: o.ms, Info: notes}
}

// promptRow makes an info row naming the remote when git or ssh refused to
// ask for a password. A required check keeps its row, so a refused prompt
// still fails it.
func promptRow(row render.Row, o outcome, required bool) render.Row {
	if required || row.Ok && len(row.Info) == 0 {
		return row
	}
	said := strings.Join(append(append([]string{o.stderr.text()}, row.Errors...), row.Info...), "\n")
	remote, refused := gitx.RefusedPrompt(said)
	if !refused {
		return row
	}
	return render.Row{Name: row.Name, Ok: true, FilesChecked: -1, Ms: row.Ms, Info: appendNote(row.Info, gitx.PromptNote(remote))}
}

// timedOutErrors are a stopped row's error lines: the total it ran past, its
// last stderr line, then any hint.
func timedOutErrors(c resolved, o outcome, hint string) []string {
	errs := []string{stoppedLine(c)}
	if last := o.stderr.lastLine(); last != "" {
		errs = append(errs, "Last output: "+last)
	}
	if hint != "" {
		errs = append(errs, hint)
	}
	return errs
}

// internalNote reports whether the check could not judge and says why. A
// printed result with ok false is a finding whatever the exit code.
func internalNote(o outcome) (string, bool) {
	switch {
	case o.startErr != "":
		return "check could not start: " + o.startErr, true
	case o.crashed != "":
		return "check ended without a result (" + o.crashed + ")", true
	case judged(o.exit) || !o.res.Ok:
		return "", false
	}
	return exitNote(o), true
}

// exitNote says why a resulting check exited other than 0 or 1.
// Exit 3 with the check's own info needs no note.
func exitNote(o outcome) string {
	if o.exit == checkkit.ExitInternal && len(o.res.Info) > 0 {
		return ""
	}
	return fmt.Sprintf("check could not judge (exit %d)", o.exit)
}

// judged reports whether a protocol exit code carries a verdict: 0 passed,
// 1 found problems.
func judged(exit int) bool {
	return exit == 0 || exit == 1
}

// appendNote appends note to notes unless it is empty.
func appendNote(notes []string, note string) []string {
	if note == "" {
		return notes
	}
	return append(append([]string{}, notes...), note)
}

// printSummary renders the table and total line — to stderr when any check
// failed, so failure output stays together, or when stdout carries JSON.
func printSummary(rows []render.Row, totals render.Totals, breach string) {
	p := render.NewPalette()
	table := render.Table(rows, render.TermCols(), p)
	total := render.TotalLine(totals, p)
	out := humanOut(totals)
	fmt.Fprintln(out, table)
	fmt.Fprintln(out, total)
	fmt.Fprintln(out, cmp.Or(breach, slowestLine(rows)))
}

// humanOut is where text for people goes after a run: stdout, unless a
// check failed or stdout carries JSON.
func humanOut(totals render.Totals) *os.File {
	if totals.Failure > 0 || formatJSON {
		return os.Stderr
	}
	return os.Stdout
}

// parseArgv returns the check named by the first non-flag argument and the
// args forwarded to it: everything after its name except --all. With no
// name, the full suite runs and nothing is forwarded.
func parseArgv(argv []string) (spec string, passthrough []string) {
	for i, a := range argv {
		if a != "" && !strings.HasPrefix(a, "-") {
			return a, withoutAll(argv[i+1:])
		}
	}
	return "", nil
}

// withoutAll drops the runner's own --all flag from args.
func withoutAll(args []string) []string {
	var out []string
	for _, a := range args {
		if a != allFlag {
			out = append(out, a)
		}
	}
	return out
}

// resolveChecks builds the check list: the one named on the CLI, else every
// check. No repo turns a check off; each passes clean where it does not apply.
func resolveChecks(spec string) ([]resolved, error) {
	if spec != "" {
		return resolveSingle(spec)
	}
	return resolveList(checkCatalog())
}

// resolveSingle resolves a CLI check name into a one-element list; an empty
// list means Unknown check.
func resolveSingle(spec string) ([]resolved, error) {
	checks, err := resolveList([]string{spec})
	if errors.Is(err, errNotInstalled) {
		return nil, nil
	}
	return checks, err
}

// errNotInstalled marks a name with no check binary beside the runner.
var errNotInstalled = errors.New("Check binary not installed")

// resolveList resolves each name in order through describeAll, finding every
// binary first.
func resolveList(names []string) ([]resolved, error) {
	prebuild(names)
	progs := make([]checkkit.Program, len(names))
	for i, name := range names {
		if _, ok := failedFetch(name); ok {
			continue
		}
		prog, err := programFor(name)
		if err != nil {
			return nil, err
		}
		progs[i] = prog
	}
	return describeAll(names, progs), nil
}

// describeCheck runs one check's --describe handshake.
func describeCheck(name string, prog checkkit.Program) resolved {
	desc, describeErr := describe(prog)
	r := asLocal(resolved{name: name, prog: prog, desc: desc, describeErr: describeErr})
	if describeErr == "" {
		r.needs = cmp.Or(r.needs, protocolMismatch(name, desc), unhonored(name, desc))
	}
	return r
}

// protocolMismatch says why a check of another protocol cannot run, naming
// both versions and the fix, or returns "" when they match.
func protocolMismatch(name string, desc checkkit.Describe) string {
	spoken := checkkit.ProtocolOf(desc)
	if spoken == checkkit.Protocol {
		return ""
	}
	fix := "reinstall it: " + installCommand(name)
	if _, local := localBins[name]; local {
		fix = "update the repo's own check to protocol " + strconv.Itoa(checkkit.Protocol)
	}
	return fmt.Sprintf("check %s speaks check protocol %d, but this fitness speaks protocol %d; %s", name, spoken, checkkit.Protocol, fix)
}

// installCommand is the command that installs check name on its own, from
// the checks repo FITNESS_CHECKS_REPO names.
func installCommand(name string) string {
	return "go install github.com/" + conf.ChecksRepo() + "/cmd/" + checkkit.BinPrefix + name + "@latest"
}

// protocolVar tells a check the protocol version this fitness speaks.
func protocolVar() string {
	return checkkit.ProtocolEnv + "=" + strconv.Itoa(checkkit.Protocol)
}

// describeAll resolves each named program: a built-in check in this process,
// and every other through its --describe handshake, all at once.
func describeAll(names []string, progs []checkkit.Program) []resolved {
	checks := make([]resolved, len(names))
	var spawned []int
	for i, name := range names {
		if c, ok := describeBuiltin(name, progs[i]); ok {
			checks[i] = c
			continue
		}
		if _, ok := failedFetch(name); ok {
			// No program to ask, so the run keeps it out with its note.
			checks[i] = resolved{name: name, desc: checkkit.Describe{Name: name}}
			continue
		}
		spawned = append(spawned, i)
	}
	described := par.Map(len(spawned), len(spawned), func(k int) resolved {
		return describeCheck(names[spawned[k]], progs[spawned[k]])
	})
	for k, i := range spawned {
		checks[i] = described[k]
	}
	return checks
}

// describeBuiltin reads local-branch's metadata in this process, since this
// executable holds the check. ok is false for any other program.
func describeBuiltin(name string, prog checkkit.Program) (resolved, bool) {
	if name != localBranch || prog.Name != checkkit.BinPrefix+name {
		return resolved{}, false
	}
	desc, ok := checkkit.DescribeOf(localBranchMain)
	if !ok {
		return resolved{}, false
	}
	desc.Summary = cmp.Or(desc.Summary, firstSentence(localBranchDoc()))
	return resolved{name: name, prog: prog, desc: desc}, true
}

// describeFailed starts the info note of a check that gave no metadata.
const describeFailed = "--describe gave no metadata, so the check ran with defaults: "

// describeLimit is how long a check has to answer --describe. A busy machine
// can hold a sound check past it, so one more try has describeAgainLimit.
const (
	describeLimit      = 2 * time.Second
	describeAgainLimit = 10 * time.Second
)

// describe gives a program's metadata, or a note saying why it has none. It
// asks the program once per process.
func describe(prog checkkit.Program) (d checkkit.Describe, note string) {
	if d, ok := bundledDescribe(prog); ok {
		return d, ""
	}
	asked, _ := handshakes.LoadOrStore(prog.Path+"\x00"+prog.Name, sync.OnceValues(func() (checkkit.Describe, string) {
		return askDescribe(prog)
	}))
	return asked.(func() (checkkit.Describe, string))()
}

// handshakes holds each program's one handshake, answered or not, by path
// and name.
var handshakes sync.Map

// askDescribe runs prog's handshake, once more when the first ran past its
// limit. A program that fails is not asked again.
func askDescribe(prog checkkit.Program) (d checkkit.Describe, note string) {
	line, why, overran := describeLine(prog, describeLimit)
	if overran {
		line, why, overran = describeLine(prog, describeAgainLimit)
	}
	if overran {
		why = fmt.Sprintf("it ran past %s, then past %s when asked again", describeLimit, describeAgainLimit)
	}
	if why != "" {
		return d, describeFailed + why
	}
	if err := json.Unmarshal(line, &d); err != nil {
		return checkkit.Describe{}, describeFailed + err.Error()
	}
	return d, ""
}

// describeLine is the line prog prints for --describe within limit. why says
// how prog failed, and overran that limit stopped it.
func describeLine(prog checkkit.Program, limit time.Duration) (line []byte, why string, overran bool) {
	var stdout bytes.Buffer
	cmd, err := checkkit.Start(func() *exec.Cmd {
		cmd := prog.Command("--describe")
		cmd.Env = append(os.Environ(), protocolVar())
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Stdout = &stdout
		return cmd
	})
	if err != nil {
		return nil, err.Error(), false
	}
	overran, err = waitWithin(cmd, limit)
	if overran {
		return nil, "", true
	}
	if err != nil {
		return nil, failedWith(err), false
	}
	return checkkit.LastJSONLine(stdout.Bytes()), "", false
}

// failedWith says how a program that ended with err failed: its exit code,
// or the signal that ended it.
func failedWith(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.Exited() {
		return fmt.Sprintf("it failed with exit code %d", exit.ExitCode())
	}
	return fmt.Sprintf("it failed: %v", err)
}

// waitWithin waits for cmd to end and returns its error. Past limit it kills
// cmd's process group and reports the overrun.
func waitWithin(cmd *exec.Cmd, limit time.Duration) (overran bool, err error) {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return false, err
	case <-time.After(limit):
		killGroup(cmd.Process.Pid, syscall.SIGKILL)
		return true, <-done
	}
}

// shareTrackedFiles lists tracked files once for a run of several checks.
// A run of one check lists its own.
func shareTrackedFiles(root string, checks []resolved) (walkfs.Shared, error) {
	if len(checks) < 2 {
		return walkfs.Shared{Remove: func() {}}, nil
	}
	return takeTracked(root)
}

// running holds the process group of every running check, so an interrupt
// can stop them and the heartbeat can name them.
var running = struct {
	sync.Mutex
	pids map[int]liveCheck
}{pids: map[int]liveCheck{}}

// trackRunning records a started check's process group until the returned
// func runs.
func trackRunning(pid int, c liveCheck) (done func()) {
	running.Lock()
	running.pids[pid] = c
	running.Unlock()
	return func() {
		running.Lock()
		delete(running.pids, pid)
		running.Unlock()
	}
}

// signalRunning passes sig to every running check's process group.
func signalRunning(sig syscall.Signal) {
	running.Lock()
	defer running.Unlock()
	for pid := range running.pids {
		killGroup(pid, sig)
	}
}

// stopOnInterrupt passes an interrupt, hangup, or terminate signal to the
// running checks, runs cleanup, then ends the run as the signal would have. A
// signal ignored at start stays ignored, and the returned func stops listening.
func stopOnInterrupt(cleanup func()) (stop func()) {
	var caught []os.Signal
	for _, s := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			caught = append(caught, s)
		}
	}
	if len(caught) == 0 {
		return func() {}
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, caught...)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-sigs:
			signalRunning(sig.(syscall.Signal))
			cleanup()
			signal.Reset(sig)
			_ = syscall.Kill(os.Getpid(), sig.(syscall.Signal))
		case <-done:
		}
	}()
	return func() {
		signal.Stop(sigs)
		close(done)
	}
}

// contextEnv is the environment every check receives, set per run so an
// inherited value never leaks into a full scan or another repo.
func contextEnv(root string, checks []resolved, all bool, scope []string, msg string) ([]string, error) {
	staged, err := stalledOnly(gitx.Repo(root).StagedFiles())
	if err != nil {
		return nil, err
	}
	scope, err = scopeEnv(root, all, scope, staged)
	if err != nil {
		return nil, err
	}
	packages, err := packagesEnv(root)
	if err != nil {
		return nil, err
	}
	env := os.Environ()
	for _, name := range []string{changedFilesEnv, walkfs.TrackedFilesEnv, comments.ViewsEnv, checkkit.ScopeFileEnv, checkkit.NetworkEnv, checkkit.PackagesEnv, "GIT_TERMINAL_PROMPT", "GH_PROMPT_DISABLED"} {
		env = withoutVar(env, name)
	}
	// A check's `git status` would otherwise refresh and rewrite the index,
	// which voids the shared tracked-file list for every later check. A
	// password prompt would wait, unseen, until the budget kills the check.
	env = append(append(env, gitx.NoPrompt(root)...), "GIT_OPTIONAL_LOCKS=0", "FITNESS_STAGED_FILES="+strings.Join(staged, "\n"))
	env = append(env, scope...)
	env = append(env, packages...)
	env = append(env, networkEnv(root, checks, msg, len(scope) > 0)...)
	return append(env, "FITNESS_ENABLED_CHECKS="+strings.Join(checkNames(checks), "\n")), nil
}

// packagesEnv is the env entry listing the package roots that the packages
// globs match, or none without the key.
func packagesEnv(root string) ([]string, error) {
	globs, err := packageGlobs(root)
	if err != nil || len(globs) == 0 {
		return nil, err
	}
	files, err := walkfs.AllFiles(root)
	if err != nil {
		return nil, err
	}
	roots, err := conf.PackageRoots(globs, files)
	if err != nil {
		return nil, err
	}
	return []string{checkkit.PackagesEnv + "=" + strings.Join(roots, "\n")}, nil
}

// packageGlobs is the packages key of root's config, nil without one.
func packageGlobs(root string) ([]string, error) {
	cfg, err := conf.Load(root)
	if err != nil || cfg == nil {
		return nil, err
	}
	return cfg.Packages, nil
}

// scopeEnv is the env entry that scopes the run: `--dir` when set, else the
// changed files, else none.
func scopeEnv(root string, all bool, scope, staged []string) ([]string, error) {
	if len(scope) > 0 {
		return scope, nil
	}
	changed, err := changedScope(root, all, staged)
	if len(changed) == 0 {
		return nil, err
	}
	return []string{changedFilesEnv + "=" + strings.Join(changed, "\n")}, nil
}

// checkNames lists the checks' names, in order.
func checkNames(checks []resolved) []string {
	names := make([]string, len(checks))
	for i, c := range checks {
		names[i] = c.name
	}
	return names
}

// stalledOnly passes on a git answer, keeping its error only when the call
// stalled. Any other failure reads as an empty answer.
func stalledOnly[T any](v T, err error) (T, error) {
	if gitx.Stalled(err) {
		return v, err
	}
	return v, nil
}

// extractInline pulls the first `--arg=value` or `--arg value` out of args
// (a following token starting with '-' means present-but-empty).
func extractInline(args []string, argName string) (value string, remaining []string, found bool) {
	for i := 0; i < len(args); i++ {
		if !found {
			if v, consumed := inlineMatch(args, i, argName); consumed > 0 {
				value, found = v, true
				i += consumed - 1
				continue
			}
		}
		remaining = append(remaining, args[i])
	}
	return value, remaining, found
}

// inlineMatch matches args[i] against `--arg=value` or `--arg value`,
// returning the value and the tokens consumed. Zero means no match, and a lone
// `--arg` consumes 1 with an empty value.
func inlineMatch(args []string, i int, argName string) (value string, consumed int) {
	a := args[i]
	if strings.HasPrefix(a, argName+"=") {
		return strings.TrimPrefix(a, argName+"="), 1
	}
	if a != argName {
		return "", 0
	}
	if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
		return args[i+1], 2
	}
	return "", 1
}

// runPool starts every check inside ends at once in startOrder, a bundle's
// checks in one process. It prints the progress line as each starts and the
// heartbeat while they run, and outcomes stay in catalog order.
func runPool(root string, checks []resolved, passthrough, env []string, ends stageEnds) []outcome {
	outcomes := make([]outcome, len(checks))
	out := newStreams(len(checks))
	heartbeat := heartbeatOn()
	if heartbeat {
		defer startHeartbeat(heartbeatEvery)()
	}
	var wg sync.WaitGroup
	groups := bundleGroups(checks)
	for _, group := range groups {
		wg.Go(func() {
			for i, o := range runBundled(root, checks, group, ends, passthrough, env, out, heartbeat) {
				outcomes[i] = o
				out.finish(i)
			}
		})
	}
	for _, i := range startOrder(checks) {
		fmt.Fprintf(os.Stderr, "  → %s\n", checks[i].name)
		if inBundle(groups, i) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			outcomes[i] = runOne(root, checks[i], ends, passthrough, env, out.watch(i, heartbeat))
			out.finish(i)
		}()
	}
	wg.Wait()
	return outcomes
}

// waitsOnline reports a fast check that reads GitHub or the network. It
// outlasts the others while using no core.
func waitsOnline(c resolved) bool {
	return stageOf(c) != checkkit.StageTests && readsOnline(c.desc)
}

// startOrder lists check indices by startRank, keeping catalog order
// within each rank.
func startOrder(checks []resolved) []int {
	order := make([]int, len(checks))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(startRank(checks[a]), startRank(checks[b]))
	})
	return order
}

// startRank starts the checks that wait on GitHub or the network first,
// since they wait longest, then the test runners, then the rest.
func startRank(c resolved) int {
	switch {
	case waitsOnline(c):
		return 0
	case stageOf(c) == checkkit.StageTests:
		return 1
	}
	return 2
}

// runOne execs a single check in its own process group, and kills the group
// once its stage's total runs out. Its stderr goes to
// w's stream.
func runOne(root string, c resolved, ends stageEnds, passthrough, env []string, w watch) outcome {
	args := append([]string{"--root", root}, passthrough...)
	budget, cut := deadlineBudget(ends.limit(checkkit.StageOf(c.desc)))
	if budget <= 0 {
		return outcome{stderr: w.stderr, cut: cut, neverStarted: true}
	}
	var stdout bytes.Buffer
	live := liveCheck{name: c.name, start: time.Now(), limit: budget}
	cmd, err := checkkit.Start(func() *exec.Cmd {
		cmd := c.prog.Command(args...)
		cmd.Dir = root
		cmd.Env = append(append(append([]string{}, env...), "FITNESS_CHECK_NAME="+c.name, protocolVar()), checkDirEnv(c.name)...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Stdout = &stdout
		cmd.Stderr = w.stderr
		return cmd
	})
	if err != nil {
		return outcome{stderr: w.stderr, startErr: err.Error()}
	}
	defer trackRunning(cmd.Process.Pid, live)()
	defer warnHalfway(live, w.heartbeat)()
	timedOut := waitWithBudget(cmd, live.limit)
	ms := ranMs(c, live.start, timedOut, cut)

	o := outcome{ms: ms, started: live.start, ended: time.Now(), cpu: cpuOf(cmd.ProcessState), stderr: w.stderr, timedOut: timedOut, cut: timedOut && cut}
	if timedOut {
		return o
	}
	return brokenScan(c, decodeOutcome(o, cmd, stdout.Bytes()))
}

// waitWithBudget waits for cmd within budget; on overrun it TERMs the
// process group, then KILLs the group after a grace period. Reports whether the check
// timed out.
func waitWithBudget(cmd *exec.Cmd, budget time.Duration) bool {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
		return false
	case <-time.After(budget):
	}
	killGroup(cmd.Process.Pid, syscall.SIGTERM)
	if exitedWithin(done, 2*time.Second) {
		// The check is gone, but a tool it started may ignore the stop
		// signal; kill whatever is left in its group.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		return true
	}
	killGroup(cmd.Process.Pid, syscall.SIGKILL)
	<-done
	return true
}

// exitedWithin reports whether the check exits within grace.
func exitedWithin(done <-chan error, grace time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(grace):
		return false
	}
}

// decodeOutcome parses the check's protocol result from stdout and keeps its
// exit code. A non-JSON tail marks the outcome crashed.
func decodeOutcome(o outcome, cmd *exec.Cmd, stdout []byte) outcome {
	o.exit = cmd.ProcessState.ExitCode()
	var res checkkit.Result
	if err := json.Unmarshal(checkkit.LastJSONLine(stdout), &res); err != nil {
		o.crashed = cmd.ProcessState.String()
		return o
	}
	o.res = res
	var marks struct{ Reused, Cached bool }
	_ = json.Unmarshal(checkkit.LastJSONLine(stdout), &marks) // the line already parsed as a result
	o.reused, o.cached = marks.Reused, marks.Cached
	return o
}

// cpuOf is the user plus system time a finished process and its waited-on
// children spent, or 0 before it finishes.
func cpuOf(s *os.ProcessState) time.Duration {
	if s == nil {
		return 0
	}
	return s.UserTime() + s.SystemTime()
}

// killGroup signals the whole process group, falling back to the pid.
func killGroup(pid int, sig syscall.Signal) {
	if err := syscall.Kill(-pid, sig); err != nil {
		_ = syscall.Kill(pid, sig)
	}
}

// trimFloat renders seconds without trailing zeros (5, 0.2, 1.5).
func trimFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
