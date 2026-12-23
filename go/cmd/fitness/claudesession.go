package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// hookLogName is the file in which `fitness claude-hook` keeps one JSON line
// per judged hook event and one total per ended session. Past rotateBytes it
// moves to claude-hooks.jsonl.old, and writing it never fails a hook.
const hookLogName = "claude-hooks.jsonl"

// hookLogLine is one judged event in the log.
type hookLogLine struct {
	// Time is when the hook answered, in UTC.
	Time time.Time `json:"time"`
	// Session is Claude Code's session ID.
	Session string `json:"session"`
	// Event is the hook event, such as PostToolUse or Stop.
	Event string `json:"event"`
	// Tool is the tool the event judged, absent for a stop or start.
	Tool string `json:"tool,omitempty"`
	// Blocked says whether the hook blocked or denied the event.
	Blocked bool `json:"blocked"`
	// Failed is how many checks failed.
	Failed int `json:"failedChecks"`
	// Lines is how many finding lines those checks printed.
	Lines int `json:"findingLines"`
	// Checks names the failed checks.
	Checks []string `json:"checks,omitempty"`
	// MessageChars is the length of the message Claude read.
	MessageChars int `json:"messageChars,omitempty"`
	// MessageTokens is that message's estimated tokens, by charsPerToken.
	MessageTokens int `json:"messageTokens,omitempty"`
	// Ms is how long the hook took.
	Ms int64 `json:"ms"`
	// Error is why the hook could not judge.
	Error string `json:"error,omitempty"`
}

// hookTally sums the judged events of one kind in a session.
type hookTally struct {
	Runs   int   `json:"runs"`
	Blocks int   `json:"blocks"`
	Failed int   `json:"failedChecks"`
	Lines  int   `json:"findingLines"`
	Ms     int64 `json:"ms"`
}

// sessionTotal is the line SessionEnd adds for a session with a judged event.
// Without a readable transcript it ends at hookMs.
type sessionTotal struct {
	// Time is when the session ended, in UTC.
	Time time.Time `json:"time"`
	// Session is Claude Code's session ID.
	Session string `json:"session"`
	// Event is SessionEnd.
	Event string `json:"event"`
	// Hooks holds runs, blocks, failedChecks, findingLines and ms per event.
	Hooks map[string]hookTally `json:"hooks"`
	// HookMs is the time spent inside fitness hooks.
	HookMs int64 `json:"hookMs"`
	*transcriptCost
}

// blockMarksName is the folder in Fitness's cache folder that marks each
// block a key allows once.
const blockMarksName = "claude-hook-blocks"

// blockMarkAge is how long a block's mark lasts, which keeps the folder small.
const blockMarkAge = 24 * time.Hour

// subagentDeadline cuts the subagent's fast checks inside the hook's 300 s
// timeout, so its findings still reach Claude. The test stage waits for
// Claude's stop.
const subagentDeadline = 4*time.Minute + 30*time.Second

// startDeadline cuts the start's checks well inside the hook's 30 s timeout.
const startDeadline = 15 * time.Second

// startFiles caps the files a session start judges.
const startFiles = 200

// startJob runs the edit checks on the files the session's branch changed,
// committed or not, whenever a session starts, resumes, clears or compacts.
// On the default branch or a detached HEAD it adds nothing.
func startJob(in claudeHookInput) (hookJob, bool, error) {
	root, ok := fitnessRoot(in.Cwd)
	if !ok || gitx.FeatureBranch(root) == "" {
		return hookJob{}, false, nil
	}
	scope, err := branchScope(root)
	subject := "the branch's changed files"
	if len(scope) > startFiles {
		subject = fmt.Sprintf("the first %d of the branch's %d changed files", startFiles, len(scope))
		scope = scope[:startFiles]
	}
	job := hookJob{root: root, subject: subject, keep: editCheck, args: scope, deadline: startDeadline}
	return job, len(scope) > 0, err
}

// branchScope is a `--file` argument per existing file that HEAD changes
// since its merge base with origin's default branch, or leaves uncommitted.
func branchScope(root string) ([]string, error) {
	repo := gitx.Repo(root)
	committed, err := repo.ChangedSince(gitx.DefaultBase(root))
	uncommitted, err2 := repo.Uncommitted()
	return fileScope(root, append(committed, uncommitted...)), errors.Join(err, err2)
}

// subagentJob runs the file and git checks that fit a subagent stop on the
// uncommitted files it edited, in its last edit's repo. It blocks each
// subagent once, and passes one that edited nothing.
func subagentJob(in claudeHookInput) (hookJob, bool, error) {
	edited := transcriptEdits(in.AgentTranscript)
	if in.StopActive || len(edited) == 0 {
		return hookJob{}, false, nil
	}
	root, ok := fitnessRoot(filepath.Dir(edited[len(edited)-1]))
	if !ok {
		return hookJob{}, false, nil
	}
	scope, err := uncommittedScope(root)
	scope = slices.DeleteFunc(scope, func(arg string) bool {
		return !slices.Contains(edited, realPath(filepath.Join(root, strings.TrimPrefix(arg, fileFlag+"="))))
	})
	once := "SubagentStop\x00" + in.Session + "\x00" + cmp.Or(in.AgentID, in.AgentTranscript)
	job := hookJob{root: root, subject: "the subagent's changed files", keep: subagentCheck, args: scope,
		once: once, deadline: subagentDeadline}
	return job, len(scope) > 0, err
}

// subagentCheck keeps the stop's fast checks for a subagent stop.
func subagentCheck(c listed) bool {
	return stopCheck(c) && c.Stage == checkkit.StageFast
}

// blockOnce passes a block whose key Fitness already recorded, and records a
// new one. Claude Code may not mark a repeat stop active, so this stops a loop.
func (job hookJob) blockOnce(result hookResult) hookResult {
	if job.once != "" && result.reason != "" && !firstBlock(job.once) {
		result.reason = ""
	}
	return result
}

// firstBlock records key in the cache folder and reports whether it was new.
// When no mark can be kept, every block counts as the first.
func firstBlock(key string) bool {
	cache, err := distribution.CacheDir()
	dir := filepath.Join(cache, blockMarksName)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return true
	}
	defer pruneMarks(dir, blockMarkAge)
	sum := sha256.Sum256([]byte(key))
	mark, err := os.OpenFile(filepath.Join(dir, hex.EncodeToString(sum[:])), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_ = mark.Close()
	}
	return !errors.Is(err, os.ErrExist)
}

// transcriptLine is the part of a transcript line that names a tool call.
type transcriptLine struct {
	Message struct {
		Content []struct {
			Type, Name string
			Input      struct {
				FilePath     string `json:"file_path"`
				NotebookPath string `json:"notebook_path"`
			}
		}
	}
}

// transcriptEdits lists the real paths the edit tools wrote in a transcript,
// in order, or none when it cannot be read.
func transcriptEdits(path string) []string {
	var edited []string
	_ = eachLine(path, func(raw []byte) { edited = append(edited, lineEdits(raw)...) })
	return edited
}

// promptLine is the part of a transcript line that names its turn.
type promptLine struct {
	Type     string `json:"type"`
	PromptID string `json:"promptId"`
	UUID     string `json:"uuid"`
	Message  struct {
		Content any `json:"content"`
	} `json:"message"`
}

// feedbackPrefix starts the user line that carries a Stop hook's block.
const feedbackPrefix = "Stop hook feedback:"

// turnOf names the turn a transcript is in: its last prompt's ID, which a
// Stop hook's feedback shares. Without IDs it is the last typed prompt's uuid.
func turnOf(path string) string {
	turn := ""
	_ = eachLine(path, func(raw []byte) {
		var line promptLine
		if json.Unmarshal(raw, &line) == nil && line.Type == "user" {
			turn = cmp.Or(line.PromptID, typedPrompt(line), turn)
		}
	})
	return turn
}

// typedPrompt is the uuid of a user line that holds a prompt, or "" for a
// tool result or a Stop hook's feedback.
func typedPrompt(line promptLine) string {
	text, ok := line.Message.Content.(string)
	if !ok || strings.HasPrefix(text, feedbackPrefix) {
		return ""
	}
	return line.UUID
}

// eachLine calls fn with each line of the file at path, however long. It
// returns the error that stopped reading, or nil at the end.
func eachLine(path string, fn func([]byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			fn(line)
		}
		if err != nil {
			return ignoreEOF(err)
		}
	}
}

// ignoreEOF is err, or nil at the end of the input.
func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// lineEdits lists the real paths the edit tool calls of one transcript line
// wrote. A line that is no assistant message names none.
func lineEdits(raw []byte) []string {
	var line transcriptLine
	_ = json.Unmarshal(raw, &line)
	var edited []string
	for _, c := range line.Message.Content {
		path := cmp.Or(c.Input.FilePath, c.Input.NotebookPath)
		if c.Type == "tool_use" && slices.Contains(editTools, c.Name) && path != "" {
			edited = append(edited, realPath(path))
		}
	}
	return edited
}

// verdictFor is the JSON Claude Code reads for event: a denial before a
// tool runs, context at a start, else a block.
func verdictFor(event, reason string) any {
	switch event {
	case "PreToolUse":
		return map[string]any{"hookSpecificOutput": map[string]string{
			"hookEventName": event, "permissionDecision": "deny", "permissionDecisionReason": reason,
		}}
	case "SessionStart":
		return map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": event, "additionalContext": reason}}
	}
	return map[string]string{"decision": "block", "reason": reason}
}

// warningFor is the JSON that shows a warning to Claude and to the person,
// and leaves the call to the usual permissions.
func warningFor(event, warning string) any {
	return map[string]any{
		"systemMessage":      warning,
		"hookSpecificOutput": map[string]string{"hookEventName": event, "additionalContext": warning},
	}
}

// logHookEvent records a judged or failed event, or the session's total when
// it ends. The log is best effort: a failure to write it never fails the hook.
func logHookEvent(in claudeHookInput, result hookResult, judgeErr error, took time.Duration) {
	cfg, root := hookLogIn(in.Cwd)
	file, err := hookLogFile(cfg, root)
	switch {
	case err != nil:
	case logsRun(file, in, result, judgeErr):
		chars := utf8.RuneCountInString(result.reason)
		appendLogLine(file, cfg.RotateBytes, hookLogLine{Time: time.Now().UTC(), Session: in.Session, Event: in.Event, Tool: in.Tool,
			Blocked: result.reason != "", Failed: result.failed, Lines: result.lines, Checks: unique(result.checks),
			MessageChars: chars, MessageTokens: estimatedTokens(chars, cfg.CharsPerToken), Ms: took.Milliseconds(),
			Error: errText(judgeErr, cfg.ErrorBytes)})
	case endsSession(in):
		appendTotal(file, cfg, in.Session, in.Transcript)
	}
}

// hookLogIn is the hook log's keys in the config of the repo holding dir,
// and that repo's root. Outside a repo, or with a config it cannot read,
// each key takes its default, since the log never fails the hook.
func hookLogIn(dir string) (conf.HookLog, string) {
	root := repoAbove(dir)
	cfg, err := conf.HookLogOf(root)
	if err != nil {
		return conf.Defaults.HookLog, root
	}
	return cfg, root
}

// stopsAgain reports whether the event is a stop marked active, first
// copy, which the hook lets through after its block.
func stopsAgain(in claudeHookInput) bool {
	return in.StopActive && in.Session != "" && firstDelivery(in.raw)
}

// stopBlocked reports whether fitness blocked the session's last logged
// stop. A stop marked active after another hook's block is no fitness run.
func stopBlocked(file, session string) bool {
	lines, _ := sessionLines(file, session)
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i].Event == "Stop" {
			return lines[i].Blocked
		}
	}
	return false
}

// estimatedTokens is about how many tokens a text of chars characters
// costs: one per perToken characters, rounded up.
func estimatedTokens(chars, perToken int) int {
	return (chars + perToken - 1) / perToken
}

// unique is names without repeats, in first-seen order.
func unique(names []string) []string {
	var out []string
	for _, name := range names {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// endsSession reports whether the event is the first copy of a named
// session's end.
func endsSession(in claudeHookInput) bool {
	return in.Event == "SessionEnd" && in.Session != "" && firstDelivery(in.raw)
}

// errText is err's message, cut to limit bytes, or "" for none.
func errText(err error, limit int) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	if len(text) > limit {
		text = strings.ToValidUTF8(text[:limit], "") + "…"
	}
	return text
}

// appendTotal adds the session's total per event and its transcript's
// cost, when its log reads whole and holds any judged event. A session
// fitness never judged costs no transcript read.
func appendTotal(file string, cfg conf.HookLog, session, transcript string) {
	lines, err := sessionLines(file, session)
	if err != nil || len(lines) == 0 {
		return
	}
	sums, hookMs := map[string]hookTally{}, int64(0)
	for _, line := range lines {
		sums[line.Event] = sums[line.Event].add(line)
		hookMs += line.Ms
	}
	appendLogLine(file, cfg.RotateBytes, sessionTotal{Time: time.Now().UTC(), Session: session, Event: "SessionEnd", Hooks: sums,
		HookMs: hookMs, transcriptCost: costOf(transcript, lines, cfg.WaitCommands)})
}

// repoAbove is the nearest folder from dir up that holds a .git entry, or
// "" for none. It runs no git, which keeps the edit hook fast.
func repoAbove(dir string) string {
	if dir == "" {
		return ""
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// hookLogFile is the log's path in cfg's folder, which starts at root when
// relative, its folder made.
func hookLogFile(cfg conf.HookLog, root string) (string, error) {
	dir, err := logFolder(cfg.Folder, root)
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	return filepath.Join(dir, hookLogName), err
}

// logFolder is the folder the hookLog.folder key names, or the fitness
// cache folder when it names none.
func logFolder(folder, root string) (string, error) {
	switch {
	case folder == "":
		return distribution.CacheDir()
	case folder == "~" || strings.HasPrefix(folder, "~/"):
		home, err := os.UserHomeDir()
		return filepath.Join(home, folder[1:]), err
	case filepath.IsAbs(folder):
		return folder, nil
	}
	return filepath.Abs(filepath.Join(root, folder))
}

// appendLogLine adds v as one JSON line. Under a lock, so two hooks never
// rotate at once, it first moves a log past limit bytes to a .old file.
func appendLogLine(file string, limit int, v any) {
	raw, err := json.Marshal(v)
	lock, lockErr := lockFile(file + ".lock")
	if err != nil || lockErr != nil {
		return
	}
	defer lock.Close()
	rotateLog(file, limit)
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(raw, '\n'))
}

// rotateLog moves a log past limit bytes to its .old file.
func rotateLog(file string, limit int) {
	if info, err := os.Stat(file); err == nil && info.Size() > int64(limit) {
		_ = os.Rename(file, file+".old")
	}
}

// sessionLines lists the judged events of session in order, across the
// .old file the log rotated into and the log.
func sessionLines(file, session string) ([]hookLogLine, error) {
	var lines []hookLogLine
	err := errors.Join(linesOf(file+".old", session, &lines), linesOf(file, session, &lines))
	return lines, err
}

// linesOf adds the judged events of session in one log file to lines. A
// missing file adds none.
func linesOf(file, session string, lines *[]hookLogLine) error {
	err := eachLine(file, func(raw []byte) {
		if line, ok := judgedIn(raw, session); ok {
			*lines = append(*lines, line)
		}
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// judgedIn decodes a log line and reports whether it is a judged event of
// session.
func judgedIn(raw []byte, session string) (hookLogLine, bool) {
	var line hookLogLine
	err := json.Unmarshal(raw, &line)
	return line, err == nil && line.Session == session && line.Event != "SessionEnd"
}

// add counts one judged event into the tally.
func (t hookTally) add(line hookLogLine) hookTally {
	t.Runs++
	t.Failed += line.Failed
	t.Lines += line.Lines
	t.Ms += line.Ms
	if line.Blocked {
		t.Blocks++
	}
	return t
}

// logsRun reports whether the event gets its own line, as a judged or
// failed event or a stop run again does.
func logsRun(file string, in claudeHookInput, result hookResult, judgeErr error) bool {
	return result.ran || judgeErr != nil || stopsAgain(in) && stopBlocked(file, in.Session)
}
