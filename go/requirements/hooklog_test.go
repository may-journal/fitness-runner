package requirements

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// tokens is one reply's usage: input, cache creation, cache read and
// output tokens, in the order the hook log names them.
type tokens [4]int

// MarshalJSON writes the usage as the hook log does.
func (u tokens) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]int{"input": u[0], "cacheCreation": u[1], "cacheRead": u[2], "output": u[3]})
}

// UnmarshalJSON reads the usage as the hook log writes it.
func (u *tokens) UnmarshalJSON(raw []byte) error {
	var m map[string]int
	err := json.Unmarshal(raw, &m)
	*u = tokens{m["input"], m["cacheCreation"], m["cacheRead"], m["output"]}
	return err
}

// addReply appends an assistant reply to the transcript, as Claude Code
// writes one, with its usage and, unless command is "", a Bash call.
func addReply(t *testing.T, transcript string, at time.Time, id string, use tokens, command string) {
	t.Helper()
	content := []map[string]any{{"type": "text", "text": "Working."}}
	if command != "" {
		content = append(content, map[string]any{"type": "tool_use", "id": "call_" + id, "name": "Bash", "input": map[string]any{"command": command}})
	}
	appendTranscript(t, transcript, map[string]any{"type": "assistant", "timestamp": at, "message": map[string]any{
		"id": id, "role": "assistant", "content": content, "usage": map[string]int{
			"input_tokens": use[0], "cache_creation_input_tokens": use[1], "cache_read_input_tokens": use[2], "output_tokens": use[3]}}})
}

// addResult appends the tool result that answers reply id's Bash call.
func addResult(t *testing.T, transcript string, at time.Time, id string) {
	t.Helper()
	appendTranscript(t, transcript, map[string]any{"type": "user", "timestamp": at, "message": map[string]any{
		"role": "user", "content": []map[string]any{{"type": "tool_result", "tool_use_id": "call_" + id, "content": "All checks passed."}}}})
}

// appendTranscript appends line to the transcript as one JSON line.
func appendTranscript(t *testing.T, transcript string, line map[string]any) {
	t.Helper()
	raw, err := json.Marshal(line)
	mustDo(t, err)
	f, err := os.OpenFile(transcript, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	mustDo(t, err)
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	mustDo(t, err)
}

// sessionHook runs event as session's, with its transcript, and logs in
// cache. Each call gets its own tool call ID, which keeps a repeated edit
// from passing as a copy.
func sessionHook(t *testing.T, repo, cache string, event map[string]any, session, transcript string) (string, int) {
	t.Helper()
	event["session_id"], event["transcript_path"] = session, transcript
	event["tool_use_id"] = fmt.Sprintf("call_%d", time.Now().UnixNano())
	return hookEventIn(t, repo, cache, event)
}

// loggedBlock is a block line of the hook log.
type loggedBlock struct {
	Tool          string
	Blocked       bool
	Checks        []string
	MessageChars  int
	MessageTokens int
}

// pricedBlock asserts line is the edit hook's block of cspell, sized in
// characters and a quarter of them in tokens.
func pricedBlock(t *testing.T, line string) {
	t.Helper()
	var block loggedBlock
	mustDo(t, json.Unmarshal([]byte(line), &block))
	chars := max(block.MessageChars, 40)
	want := loggedBlock{Tool: "Write", Blocked: true, Checks: []string{"cspell"}, MessageChars: chars, MessageTokens: (chars + 3) / 4}
	if fmt.Sprint(block) != fmt.Sprint(want) {
		t.Errorf("want a Write block naming cspell, its message's characters, and a quarter of them in tokens, got:\n%s", line)
	}
}

// loggedSession is a SessionEnd total of the hook log.
type loggedSession struct {
	Event          string
	HookMs, WallMs int64
	WaitMs         int64
	Tokens         tokens
	Hooks          map[string]struct{ Ms int64 }
	Fixes          []loggedFix
}

// loggedFix is one block's price in a SessionEnd total.
type loggedFix struct {
	Event, Tool string
	Checks      []string
	Allowed     bool
	Ms          int64
	Tokens      tokens
}

// sessionShape is what a total must show, with its clock times reduced to
// whether they are in range.
type sessionShape struct {
	Event              string
	Tokens             tokens
	FromPrompt         bool
	WaitMs             int64
	HookTimed, HookSum bool
}

// pricedSession asserts line totals the session's transcript: its tokens,
// its wall time from the first prompt, its waits and each block's fix.
func pricedSession(t *testing.T, line string, want tokens) {
	t.Helper()
	var total loggedSession
	mustDo(t, json.Unmarshal([]byte(line), &total))
	got := sessionShape{total.Event, total.Tokens, total.WallMs >= 90000, total.WaitMs, total.HookMs > 0, total.HookMs == total.Hooks["PostToolUse"].Ms+total.Hooks["Stop"].Ms}
	if got != (sessionShape{"SessionEnd", want, true, 30000, true, true}) {
		t.Errorf("want tokens %v, 90s of wall time from the prompt, one 30s wait and the hooks' time; got %+v:\n%s", want, got, line)
	}
	wantFixes := []loggedFix{{"PostToolUse", "Write", []string{"cspell"}, true, 1, tokens{5, 0, 900, 70}}, {"Stop", "", []string{"cspell"}, true, 1, tokens{2, 0, 0, 2}}}
	for i := range total.Fixes {
		total.Fixes[i].Ms = min(max(total.Fixes[i].Ms, 0), 1)
	}
	if fmt.Sprint(total.Fixes) != fmt.Sprint(wantFixes) {
		t.Errorf("want each block's fix, timed, to cost the replies before its next allowed run, got:\n%s", line)
	}
}

// splitFixes asserts line prices its edit block's fix at first and its
// stop block's fix at stop, counting no reply in both.
func splitFixes(t *testing.T, line string, first, stop tokens) {
	t.Helper()
	var total loggedSession
	mustDo(t, json.Unmarshal([]byte(line), &total))
	got := make([]tokens, 0, len(total.Fixes))
	for _, fix := range total.Fixes {
		got = append(got, fix.Tokens)
	}
	if fmt.Sprint(got) != fmt.Sprint([]tokens{first, stop}) {
		t.Errorf("want the edit block's fix to stop at the stop block, got:\n%s", line)
	}
}
