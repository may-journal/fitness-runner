package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// claudeHookInput is the part of a Claude Code hook's stdin JSON the hook
// reads.
type claudeHookInput struct {
	Event string `json:"hook_event_name"`
	Cwd   string `json:"cwd"`
	Tool  string `json:"tool_name"`
	Input struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Command      string `json:"command"`
	} `json:"tool_input"`
	// Session and Source name the session and, for SessionStart, whether it
	// started, resumed, cleared or compacted.
	Session string `json:"session_id"`
	Source  string `json:"source"`
	// Transcript is the session's transcript, whose last prompt names the turn.
	Transcript string `json:"transcript_path"`
	// AgentTranscript is the stopping subagent's own transcript, which names
	// the files it edited.
	AgentTranscript string `json:"agent_transcript_path"`
	// AgentID names the stopping subagent, which the hook blocks at most once.
	AgentID string `json:"agent_id"`
	// StopActive is true when Claude is already continuing because a Stop
	// hook blocked it, so the hook lets it stop this time.
	StopActive bool `json:"stop_hook_active"`
	// raw is the event as Claude Code sent it, which marks its delivery.
	raw []byte
}

// hookJob is what one event asks the hook to judge. It holds the repo, the
// subject's name, the checks, the runner arguments and any stdin.
type hookJob struct {
	root, subject string
	keep          func(listed) bool
	args          []string
	stdin         string
	// parts are the bodies a post holds, each judged alone, and talks the PR
	// conversations they may join.
	parts []postPart
	talks []prTalk
	// once is a key that blocks at most once, or "" to block every time. A
	// nonzero deadline ends the run in time for the hook's timeout.
	once     string
	deadline time.Duration
}

// editTools are the Claude tools whose edit the PostToolUse hook judges.
var editTools = []string{"Edit", "Write", "MultiEdit", "NotebookEdit"}

// findingLines caps the finding lines one verdict hands Claude.
const findingLines = 40

// duplicateWindow is how long an identical hook input counts as the same
// event, which the skill's hooks and the installed settings both received.
const duplicateWindow = 5 * time.Second

// runClaudeHook judges what one Claude Code hook event on stdin names. A
// red verdict blocks with the findings; anything else exits 0 silently.
func runClaudeHook(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "fitness claude-hook: takes no arguments; Claude Code sends the event on stdin")
		return usageExit
	}
	withBundlePath()
	start := time.Now()
	in, err := readHookInput(os.Stdin)
	var result hookResult
	if err == nil {
		result, err = judgeHookEvent(in)
	}
	logHookEvent(in, result, err, time.Since(start))
	if err != nil {
		fmt.Fprintln(os.Stderr, "fitness claude-hook: "+err.Error())
		return 1
	}
	return writeAnswer(os.Stdout, in.Event, result)
}

// withBundlePath puts this fitness's folder first on PATH, as the installer
// does, so checks find the tools the bundle ships.
func withBundlePath() {
	if exe, err := os.Executable(); err == nil {
		_ = os.Setenv("PATH", filepath.Dir(exe)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
}

// readHookInput decodes the hook event JSON from r.
func readHookInput(r io.Reader) (claudeHookInput, error) {
	var in claudeHookInput
	raw, err := io.ReadAll(r)
	if err == nil {
		err = json.Unmarshal(raw, &in)
	}
	if err != nil {
		return in, fmt.Errorf("reading the hook event: %w", err)
	}
	in.raw = raw
	return in, nil
}

// hookResult is what judging one event found: the findings that block it,
// or "" when it passes, and whether any check ran.
type hookResult struct {
	reason string
	// failed counts the failed checks, and lines their error lines.
	failed, lines int
	// checks names the failed checks.
	checks []string
	ran    bool
	// warning is what Claude reads of a call the hook lets through without judging it.
	warning string
}

// judgeHookEvent judges the event, or passes it when it names nothing
// Fitness judges.
func judgeHookEvent(in claudeHookInput) (hookResult, error) {
	job, ok, err := hookJobFor(in)
	if err != nil || !ok || !firstDelivery(in.raw) {
		return hookResult{}, err
	}
	result, err := job.judge()
	return job.blockOnce(result), err
}

// hookJobs are the jobs each judged event asks for.
var hookJobs = map[string]func(claudeHookInput) (hookJob, bool, error){
	"PostToolUse":  editJob,
	"PreToolUse":   postJob,
	"Stop":         stopJob,
	"SubagentStop": subagentJob,
	"SessionStart": startJob,
}

// hookJobFor picks the job an event asks for, or false when it asks none.
func hookJobFor(in claudeHookInput) (hookJob, bool, error) {
	job, ok := hookJobs[in.Event]
	if !ok {
		return hookJob{}, false, nil
	}
	return job(in)
}

// editJob runs the fast file checks on the file an edit tool wrote.
func editJob(in claudeHookInput) (hookJob, bool, error) {
	path := editedPath(in)
	if path == "" {
		return hookJob{}, false, nil
	}
	root, ok := fitnessRoot(filepath.Dir(path))
	if !ok {
		return hookJob{}, false, nil
	}
	// The run reads git as it starts, so those reads start now, beside
	// the one that says whether git would add the file.
	startGitReads(root, nil)
	if _, err := namedFiles(root, []string{fileFlag + "=" + path}); err != nil {
		return hookJob{}, false, nil
	}
	rel, _ := filepath.Rel(realPath(root), realPath(path))
	return hookJob{root: root, subject: filepath.ToSlash(rel), keep: editCheck, args: []string{fileFlag + "=" + path}}, true, nil
}

// editedPath is the absolute path an edit tool wrote, or "" for another tool.
func editedPath(in claudeHookInput) string {
	path := cmp.Or(in.Input.FilePath, in.Input.NotebookPath)
	if !slices.Contains(editTools, in.Tool) || path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(in.Cwd, path)
}

// postJob judges a Bash command, and every body its gh calls or a GitHub
// MCP tool would post. Each meets its checks under the target repo's config.
func postJob(in claudeHookInput) (hookJob, bool, error) {
	command, ok := commandPart(in)
	var parts []postPart
	var talks []prTalk
	if ok {
		parts = append(parts, command)
	}
	for _, post := range postsOf(in) {
		parts = append(parts, post.judged()...)
		if post.talk != nil {
			post.talk.repeat = slices.ContainsFunc(talks, post.talk.joins)
			talks = append(talks, *post.talk)
		}
	}
	return hookJob{parts: parts, talks: talks}, len(parts) > 0, nil
}

// judged is what the hook judges of a post. Each body meets its own checks,
// and the whole post the checks that declare its target.
func (post ghPost) judged() []postPart {
	root, args := postRoot(post.dir, post.repo), postArgs(post)
	var parts []postPart
	for _, part := range post.parts {
		part.root, part.args = root, args
		parts = append(parts, part)
	}
	if whole, ok := post.wholePart(); ok {
		parts = append(parts, whole)
	}
	return parts
}

// postArgs is the `fitness --blob` command line that judges post's bodies
// with its checks, at the path GitHub judges them at.
func postArgs(post ghPost) []string {
	args := []string{blobFlag, "-", "--checks=" + strings.Join(post.checks, ",")}
	if post.doc == "" {
		return args
	}
	return append(args, asFlag+"="+post.doc)
}

// postsOf is what the tool would post: a Bash command's gh calls, an
// Artifact page, or an MCP tool's GitHub post.
func postsOf(in claudeHookInput) []ghPost {
	switch in.Tool {
	case "Bash":
		return ghPostsIn(in.Input.Command, in.Cwd)
	case artifactTool:
		return artifactPosts(in)
	}
	return mcpPosts(in)
}

// postRoot is the repo whose config judges a post: the fitness repo the
// call runs in, unless the post names another. Any other post meets the
// org defaults, which "" stands for.
func postRoot(dir, repo string) string {
	root, ok := fitnessRoot(dir)
	if !ok || repo != "" && repo != gitx.OriginSlug(root) {
		return ""
	}
	return root
}

// stopJob runs every file and git check on the uncommitted files. It blocks
// once per turn, and passes while a Stop hook is active.
func stopJob(in claudeHookInput) (hookJob, bool, error) {
	if in.StopActive {
		return hookJob{}, false, nil
	}
	root, ok := fitnessRoot(in.Cwd)
	if !ok {
		return hookJob{}, false, nil
	}
	scope, err := uncommittedScope(root)
	once := "Stop\x00" + cmp.Or(in.Session, in.Transcript, root) + "\x00" + turnOf(in.Transcript)
	job := hookJob{root: root, subject: "the changed files", keep: stopCheck, args: scope, once: once}
	return job, len(scope) > 0, err
}

// uncommittedScope is a `--file` argument per uncommitted file that exists.
func uncommittedScope(root string) ([]string, error) {
	changed, err := gitx.Repo(root).Uncommitted()
	return fileScope(root, changed), err
}

// fileScope is a `--file` argument per listed file that exists, each once.
func fileScope(root string, files []string) []string {
	var scope []string
	for _, file := range files {
		arg := fileFlag + "=" + file
		if isFile(filepath.Join(root, file)) && !slices.Contains(scope, arg) {
			scope = append(scope, arg)
		}
	}
	return scope
}

// editCheck keeps the checks an edit runs: fast file checks. The test
// stage waits for the stop.
func editCheck(c listed) bool {
	return c.Scope == checkkit.ScopeFiles && c.Stage == checkkit.StageFast
}

// stopCheck keeps the checks a stop runs: every file and git check.
func stopCheck(c listed) bool {
	return c.Scope == checkkit.ScopeFiles || c.Scope == checkkit.ScopeGit
}

// judge runs the job's checks and returns their findings, with no reason
// when every check passed or none applies.
func (job hookJob) judge() (hookResult, error) {
	if len(job.parts) > 0 {
		return job.judgeParts()
	}
	args := job.args
	if job.keep != nil {
		names, err := hookChecks(job.root, job.keep)
		if err != nil || len(names) == 0 {
			return hookResult{}, err
		}
		args = append(args, "--policy=external", "--checks="+strings.Join(names, ","))
	}
	report, err := job.run(args)
	v := verdictOf(report)
	return hookResult{reason: v.text(job.subject), failed: len(v.failed), lines: len(v.lines), checks: v.failed, ran: true}, err
}

// run runs fitness with args on the job's repo and returns its report. A
// job with stdin, a deadline or a body to judge starts a second fitness,
// which the deadline can stop.
func (job hookJob) run(args []string) (runReport, error) {
	if job.stdin != "" || job.deadline != 0 || hasBlobFlag(args) {
		return runChild(job.root, job.stdin, args, job.deadline)
	}
	return runHere(job.root, args)
}

// judgeParts judges each body of a post alone and side by side. It blocks
// with the findings of every red body and every one it can't read.
func (job hookJob) judgeParts() (hookResult, error) {
	defaults, err := os.MkdirTemp("", "fitness-org-defaults-")
	if err != nil {
		return hookResult{}, err
	}
	defer os.RemoveAll(defaults)
	var total hookResult
	var reasons, warnings []string
	results := par.Map(len(job.parts)+len(job.talks), par.Processes(), func(i int) partResult {
		if i < len(job.talks) {
			return partResult{hookResult: job.talks[i].judge()}
		}
		return job.judgePart(job.parts[i-len(job.talks)], defaults)
	})
	for _, r := range results {
		if r.err != nil {
			return total, r.err
		}
		reasons, warnings = append(reasons, r.reason), append(warnings, r.warning)
		total.failed, total.lines, total.ran = total.failed+r.failed, total.lines+r.lines, true
		total.checks = append(total.checks, r.checks...)
	}
	total.reason, total.warning = joined(reasons), joined(warnings)
	return total, nil
}

// joined is the lines that say something, each once.
func joined(lines []string) string {
	return strings.Join(slices.DeleteFunc(unique(lines), func(l string) bool { return l == "" }), "\n")
}

// judgePart judges one body in its repo, or in defaults for the org
// defaults. A body the hook can't read is denied before any check runs.
func (job hookJob) judgePart(p postPart, defaults string) partResult {
	if p.unread {
		return partResult{hookResult: hookResult{reason: unreadReason(p.subject), failed: 1}}
	}
	part := job
	part.root, part.args = cmp.Or(p.root, defaults), p.args
	part.subject, part.stdin, part.parts, part.talks = p.subject, p.text, nil, nil
	result, err := part.judge()
	return partResult{result, err}
}

// unreadReason tells Claude why the hook denies a body the shell builds,
// and how to post it so the hook can judge it.
func unreadReason(subject string) string {
	return fmt.Sprintf("fitness: can't read %s before it posts, so it can't judge it. "+
		"Write the body to a file in an earlier command, then pass that file, such as with --body-file or -F body=@file.", subject)
}

// partResult is what judging one body of a post found.
type partResult struct {
	hookResult
	err error
}

// hookChecks names the checks the repo enables that keep accepts. It
// lists them from root and then returns to the folder it started in.
func hookChecks(root string, keep func(listed) bool) ([]string, error) {
	back, err := into(root)
	if err != nil {
		return nil, err
	}
	defer back()
	all, err := listChecks()
	var names []string
	for _, c := range all {
		if runnable(c) && keep(c) {
			names = append(names, c.Name)
		}
	}
	return names, err
}

// runnable reports whether the repo enables a check that is installed.
func runnable(c listed) bool {
	return c.Enabled && c.Note == ""
}

// runChild runs this fitness in root with args, feeding it stdin, and
// returns its JSON report. A nonzero deadline cuts the checks still running
// then, and stops a run that has not reported a grace period later.
func runChild(root, stdin string, args []string, deadline time.Duration) (runReport, error) {
	var result runReport
	exe, err := os.Executable()
	if err != nil {
		return result, err
	}
	ctx, cancel := childContext(deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, append([]string{formatFlag + "=json"}, args...)...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = childGrace
	cmd.Dir, cmd.Stdin = root, strings.NewReader(stdin)
	cmd.Env = append(withoutVar(withoutVar(os.Environ(), "FORCE_COLOR"), "GITHUB_ACTIONS"), "NO_COLOR=1", deadlineVar(deadline))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return result, fmt.Errorf("the checks ran past the hook's %s budget", deadline)
	}
	if json.Unmarshal(stdout.Bytes(), &result) != nil {
		return result, errors.New("fitness gave no report: " + strings.TrimSpace(cmp.Or(stderr.String(), fmt.Sprint(runErr))))
	}
	return result, nil
}

// into moves this process into root and loads the checks that repo runs. It
// returns the func that moves it back.
func into(root string) (back func(), err error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	if err := os.Chdir(root); err != nil {
		return nil, err
	}
	putBack := loadHookChecks()
	back = func() {
		putBack()
		_ = os.Chdir(dir)
	}
	if installErr != nil {
		back()
		return nil, installErr
	}
	return back, nil
}

// loadHookChecks loads the checks of the repo this process is in, unless
// they were handed over. An installed hook starts without any, and the func
// it returns lets a check run in another repo find that one's own.
func loadHookChecks() (putBack func()) {
	if !needsChecks(nil) {
		return func() {}
	}
	putBack = withEnv(map[string]*string{checkkit.ChecksDirEnv: ptr("")})
	loadChecks(nil)
	return putBack
}

// runHere runs fitness with args in root inside this process, under the
// environment runChild gives its own. It returns the report that run would
// print, and nothing the run prints reaches the hook's output.
func runHere(root string, args []string) (runReport, error) {
	restore, err := silenced(root)
	if err != nil {
		return runReport{}, err
	}
	defer restore()
	loadChecks(args)
	argv, err := ready(args)
	if err != nil {
		return runReport{}, noReport(err)
	}
	result := runSuite(argv)
	if result.err != nil {
		return runReport{}, noReport(result.err)
	}
	return reportOf(result.rows, result.found, result.code == 0), nil
}

// noReport is the error of a run that ended before it could report.
func noReport(err error) error {
	return errors.New("fitness gave no report: fitness setup: " + err.Error())
}

// silenced moves this process into root with a child run's environment,
// and sends stdout and stderr nowhere until the returned func runs. That
// func also puts back the folder and the variables it changed.
func silenced(root string) (restore func(), err error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	if err := os.Chdir(root); err != nil {
		return nil, errors.Join(err, null.Close())
	}
	putBack := withEnv(map[string]*string{"FORCE_COLOR": nil, "GITHUB_ACTIONS": nil, "NO_COLOR": ptr("1"), "PWD": &root, deadlineEnv: ptr("")})
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = null, null
	return func() {
		os.Stdout, os.Stderr = stdout, stderr
		_ = null.Close()
		putBack()
		_ = os.Chdir(dir)
	}, nil
}

// withEnv gives each named variable its value, or removes it for nil. It
// returns the func that puts back what each held before.
func withEnv(values map[string]*string) (putBack func()) {
	before := make(map[string]*string, len(values))
	for name, value := range values {
		if old, ok := os.LookupEnv(name); ok {
			before[name] = &old
		} else {
			before[name] = nil
		}
		setEnv(name, value)
	}
	return func() {
		for name, value := range before {
			setEnv(name, value)
		}
	}
}

// setEnv gives name value, or removes it for nil.
func setEnv(name string, value *string) {
	if value == nil {
		_ = os.Unsetenv(name)
		return
	}
	_ = os.Setenv(name, *value)
}

// ptr points at a copy of s.
func ptr(s string) *string {
	return &s
}

// childGrace is how long past its deadline a run may take to report, and
// then to stop its checks.
const childGrace = 5 * time.Second

// childContext ends a grace period after deadline, or only when canceled
// for none.
func childContext(deadline time.Duration) (context.Context, context.CancelFunc) {
	if deadline == 0 {
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), deadline+childGrace)
}

// deadlineVar is the environment entry that ends the run's checks after
// deadline, or an empty entry for none.
func deadlineVar(deadline time.Duration) string {
	if deadline == 0 {
		return deadlineEnv + "="
	}
	return fmt.Sprintf("%s=%d", deadlineEnv, time.Now().Add(deadline).UnixMilli())
}

// verdict is what a run's report found: failed checks, their error lines,
// checks the deadline cut, and checks a total never started.
type verdict struct {
	failed, lines, cut, notRun []string
}

// verdictOf reads a run's report into a verdict.
func verdictOf(result runReport) verdict {
	var v verdict
	for _, c := range result.Checks {
		switch {
		case c.Status == "failed":
			v.failed = append(v.failed, c.Name)
			v.lines = append(v.lines, errorLines(c.Name, c.Errors)...)
		case slices.Contains(c.Info, cutNote):
			v.cut = append(v.cut, c.Name)
		case slices.ContainsFunc(c.Info, func(line string) bool { return strings.HasPrefix(line, notRunPrefix) }):
			v.notRun = append(v.notRun, c.Name)
		}
	}
	return v
}

// errorLines tags each of a failed check's error lines with its name.
func errorLines(name string, errs []string) []string {
	var lines []string
	for _, e := range errs {
		lines = append(lines, "["+name+"] "+e)
	}
	return lines
}

// text renders the verdict for Claude: the findings, then the checks the
// deadline cut or a total never started. It is "" when every check ran and passed.
func (v verdict) text(subject string) string {
	var parts []string
	if len(v.failed) > 0 {
		parts = append(parts, v.findings(subject))
	}
	if len(v.cut) > 0 {
		parts = append(parts, fmt.Sprintf("fitness: skipped %s on %s, past the hook's deadline; run `fitness` to judge them.",
			strings.Join(v.cut, ", "), subject))
	}
	if len(v.notRun) > 0 {
		parts = append(parts, fmt.Sprintf("fitness: did not run %s on %s, past its stage's total; run `fitness` to judge them.",
			strings.Join(v.notRun, ", "), subject))
	}
	return strings.Join(parts, "\n")
}

// findings renders the failed checks and their error lines.
func (v verdict) findings(subject string) string {
	lines := v.lines
	if len(lines) > findingLines {
		lines = append(lines[:findingLines:findingLines], fmt.Sprintf("… and %d more", len(lines)-findingLines))
	}
	head := fmt.Sprintf("fitness: %s failed on %s.", strings.Join(v.failed, ", "), subject)
	tail := "Fix what they name, never the check; `fitness explain <check>` says why each exists."
	return head + "\n" + strings.Join(lines, "\n") + "\n" + tail
}

// writeAnswer prints the JSON Claude Code reads for event: a block with the
// result's reason, or its warning. A result with neither prints nothing.
func writeAnswer(out io.Writer, event string, result hookResult) int {
	var answer any
	switch {
	case result.reason != "":
		answer = verdictFor(event, result.reason)
	case result.warning != "":
		answer = warningFor(event, result.warning)
	default:
		return 0
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(answer); err != nil {
		fmt.Fprintln(os.Stderr, "fitness claude-hook: "+err.Error())
		return 1
	}
	return 0
}

// fitnessRoot returns the git root above dir when that repo uses fitness:
// it has a config file or its git hooks run fitness.
func fitnessRoot(dir string) (string, bool) {
	root, err := gitx.Repo(dir).Toplevel()
	if err != nil {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(root, conf.FileName)); err == nil {
		return root, true
	}
	return root, hooksRunFitness(root)
}

// hooksRunFitness reports whether the repo's pre-commit hook runs fitness.
func hooksRunFitness(root string) bool {
	hooksPath, err := gitx.Repo(root).Config("core.hooksPath")
	if err != nil || hooksPath == "" {
		return false
	}
	if !filepath.IsAbs(hooksPath) {
		hooksPath = filepath.Join(root, hooksPath)
	}
	shim, err := os.ReadFile(filepath.Join(hooksPath, "pre-commit"))
	return err == nil && bytes.Contains(shim, []byte("fitness"))
}

// firstDelivery reports whether this is the first copy of a hook event, as
// the skill's hooks and the settings may both run one.
func firstDelivery(raw []byte) bool {
	dir := filepath.Join(os.TempDir(), "fitness-claude-hook")
	if os.MkdirAll(dir, 0o700) != nil {
		return true
	}
	sum := sha256.Sum256(raw)
	mark := filepath.Join(dir, hex.EncodeToString(sum[:]))
	// The lock makes reading and renewing the mark one step, so of two
	// copies at once exactly one finds no fresh mark.
	lock, err := lockFile(mark + ".lock")
	if err != nil {
		return true
	}
	defer lock.Close()
	defer pruneMarks(dir, 2*duplicateWindow)
	return renewMark(mark)
}

// lockFile opens path and holds an exclusive lock on it until it is closed.
func lockFile(path string) (*os.File, error) {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

// renewMark reports whether mark was missing or older than the duplicate
// window, and stamps it now.
func renewMark(mark string) bool {
	info, err := os.Stat(mark)
	if err == nil && time.Since(info.ModTime()) < duplicateWindow {
		return false
	}
	_ = os.WriteFile(mark, nil, 0o600)
	now := time.Now()
	_ = os.Chtimes(mark, now, now)
	return true
}

// pruneMarks deletes the marks and locks in dir older than age, which no
// copy of an event or later stop still reads.
func pruneMarks(dir string, age time.Duration) {
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > age {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
