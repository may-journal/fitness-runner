package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// runHook dispatches a `fitness hook <name>` call from the one-line shims.
// Every git, ssh and gh a hook starts fails instead of asking for a password.
func runHook(name string, args []string) int {
	if err := chdirToplevel(); err != nil {
		fmt.Fprintln(os.Stderr, "fitness hook: "+err.Error())
		return 1
	}
	gitx.DisablePrompts(".")
	repairHooksPath()
	moveClaudeHooks()
	switch name {
	case "commit-msg":
		return hookCommitMsg(args)
	case "pre-commit":
		return hookPreCommit()
	case "pre-push":
		return hookPrePush()
	default:
		fmt.Fprintln(os.Stderr, "fitness hook: unknown hook "+name)
		return 1
	}
}

// moveClaudeHooks makes installed Claude hooks follow the release this hook
// runs.
func moveClaudeHooks() {
	if program, err := os.Executable(); err == nil {
		distribution.MoveClaudeHooks(program, os.Stderr)
	}
}

// chdirToplevel moves to the git working-tree root so checks and paths resolve
// the same way from any hook's working directory.
func chdirToplevel() error {
	top, err := gitx.Repo(".").Toplevel()
	if err != nil {
		return err
	}
	return os.Chdir(top)
}

// hookCommitMsg runs semantic-commit, plan-trailer, issue-link-once and
// requirements-changed in one pool, judging an amend against its parent.
func hookCommitMsg(args []string) int {
	msg, ok := readMessage(args)
	if !ok {
		return 1
	}
	markAmend()
	distribution.ReadRecordedPolicies()
	return runMessageChecks(commitMsgChecks(), msg)
}

// runMessageChecks resolves each named check as a single-check run would, runs
// environment readers together and the others one by one.
func runMessageChecks(names []string, msg string) int {
	if len(names) == 0 {
		return 0
	}
	root, checks, err := resolveMessageChecks(names)
	if err != nil {
		report.Error("fitness setup", err)
		return 1
	}
	pooled, alone := splitByMessageArg(checks)
	code := runPooledMessage(root, pooled, msg)
	for _, check := range alone {
		code = max(code, run([]string{check.name, "--message=" + msg}))
	}
	return code
}

// runPooledMessage runs the checks that read the message from the
// environment in one pool; none run nothing.
func runPooledMessage(root string, pooled []resolved, msg string) int {
	if len(pooled) == 0 {
		return 0
	}
	env, err := contextEnv(root, pooled, false, nil, msg)
	if err != nil {
		report.Error("fitness setup", err)
		return 1
	}
	return runChecks(root, "", pooled, nil, append(env, "FITNESS_CTX_MESSAGE="+msg), func() {})
}

// splitByMessageArg separates checks reading FITNESS_CTX_MESSAGE from those, such
// as a repo override, that take --message and run one at a time.
func splitByMessageArg(checks []resolved) (pooled, alone []resolved) {
	for _, check := range checks {
		if check.desc.ContextInlineArg != "" {
			pooled = append(pooled, check)
		} else {
			alone = append(alone, check)
		}
	}
	return pooled, alone
}

// resolveMessageChecks finds the repository root and resolves names there,
// failing first when the install is broken.
func resolveMessageChecks(names []string) (string, []resolved, error) {
	root, err := os.Getwd()
	if err == nil {
		err = installErr
	}
	if err != nil {
		return "", nil, err
	}
	checks, err := resolveEach(root, names)
	return root, checks, err
}

// resolveEach resolves every name as `fitness <name>` would, in order.
func resolveEach(root string, names []string) ([]resolved, error) {
	var checks []resolved
	for _, name := range names {
		named, _, err := selectedChecks(root, []string{name})
		if err != nil {
			return nil, err
		}
		checks = append(checks, named...)
	}
	return checks, nil
}

// commitMsgChecks lists the checks the commit-msg hook runs, without any
// that an external policy's disabledChecks turns off.
func commitMsgChecks() []string {
	checks := []string{"semantic-commit", "plan-trailer", "issue-link-once", "requirements-changed"}
	cfg, err := loadConfig(".")
	if err != nil {
		return checks
	}
	return slices.DeleteFunc(checks, func(c string) bool { return runsOff(cfg, c) })
}

// readMessage reads the commit message file named by the hook's first
// argument, reporting any failure on stderr.
func readMessage(args []string) (string, bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "fitness hook commit-msg: missing message file")
		return "", false
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return "", false
	}
	return string(data), true
}

// markAmend tells the checks when the commit amends HEAD.
func markAmend() {
	if amending() {
		_ = os.Setenv("FITNESS_COMMIT_AMEND", "1")
	}
}

// amending reports whether the git process running this hook was invoked with
// --amend. The shims exec the installer, which execs fitness, so the parent process is git itself.
func amending() bool {
	out, err := exec.Command("ps", "-o", "args=", "-p", strconv.Itoa(os.Getppid())).Output()
	return err == nil && amendArgs(string(out))
}

// amendArgs is the pure test over a git command line.
func amendArgs(args string) bool {
	return slices.Contains(strings.Fields(args), "--amend")
}

// hookPreCommit runs file checks, then the repo's own build and tests via an
// optional .githooks/pre-commit.local; pre-push runs .githooks/pre-push.local. The requirements check judges an
// amend on everything it changes since the amended commit's parent.
func hookPreCommit() int {
	_ = os.Setenv("FITNESS_INTERNAL_HOOK", "pre-commit")
	markAmend()
	if code := run(nil); code != 0 {
		return code
	}
	return runLocalHook(".githooks/pre-commit.local")
}

// runLocalHook runs the executable at path, a repo's own build or tests, such as
// .githooks/pre-commit.local, and refuses once the test total stops it.
func runLocalHook(path string) int {
	info, err := os.Stat(path)
	if err != nil || info.Mode()&0o100 == 0 {
		return 0
	}
	return runBudgeted(path, stageTotal(checkkit.StageTests))
}

// runBudgeted runs the program at path in its own process group, returning
// 0 when it exits cleanly within budget and 1 otherwise.
func runBudgeted(path string, budget time.Duration) int {
	cmd := exec.Command(path)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return 1
	}
	if waitWithBudget(cmd, budget) {
		fmt.Fprintf(os.Stderr, "fitness hook: %s timed out after %ss\n", path, trimFloat(budget.Seconds()))
		return 1
	}
	if !cmd.ProcessState.Success() {
		return 1
	}
	return 0
}
