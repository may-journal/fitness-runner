package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

// tokenUse counts a stretch of a session's tokens by kind, as the API
// reports each reply's usage.
type tokenUse struct {
	Input         int `json:"input"`
	CacheCreation int `json:"cacheCreation"`
	CacheRead     int `json:"cacheRead"`
	Output        int `json:"output"`
}

// addUse adds two counts.
func (u tokenUse) addUse(o tokenUse) tokenUse {
	return tokenUse{u.Input + o.Input, u.CacheCreation + o.CacheCreation, u.CacheRead + o.CacheRead, u.Output + o.Output}
}

// transcriptCost is what a session's transcript says it spent.
type transcriptCost struct {
	// Tokens counts input, cacheCreation, cacheRead and output tokens.
	Tokens tokenUse `json:"tokens"`
	// WallMs is the time from the transcript's first line to its last, idle
	// gaps included.
	WallMs int64 `json:"wallMs"`
	// WaitMs is the time in the waitCommands, overlaps counted once.
	WaitMs int64 `json:"waitMs"`
	// Fixes holds one entry per block.
	Fixes []blockFix `json:"fixes,omitempty"`
}

// blockFix is what one block cost in tokens and time. It counts up to the
// next allowed run of its event and tool, the next block or the session's end.
type blockFix struct {
	// Time is when the hook blocked.
	Time time.Time `json:"time"`
	// Event is the hook event blocked.
	Event string `json:"event"`
	// Tool is the tool blocked, where every edit tool counts as one.
	Tool string `json:"tool,omitempty"`
	// Checks names the failed checks.
	Checks []string `json:"checks,omitempty"`
	// Allowed says whether a later run passed.
	Allowed bool `json:"allowed"`
	// Ms is how long the fix took.
	Ms int64 `json:"ms"`
	// Tokens is what the fix spent.
	Tokens tokenUse `json:"tokens"`
}

// replyLine is the part of a transcript line the cost reads. That is its
// time, a reply's usage and tool calls, or the calls a result answers.
type replyLine struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Message   struct {
		ID    string `json:"id"`
		Usage *struct {
			Input         int `json:"input_tokens"`
			CacheCreation int `json:"cache_creation_input_tokens"`
			CacheRead     int `json:"cache_read_input_tokens"`
			Output        int `json:"output_tokens"`
		} `json:"usage"`
		// Content is raw, since a typed prompt holds a string there.
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// toolPart is a tool call or a tool result in a transcript line.
type toolPart struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	ToolUseID string `json:"tool_use_id"`
	Input     struct {
		Command any `json:"command"`
	} `json:"input"`
}

// reply is one API reply's usage at the time the transcript wrote it.
type reply struct {
	at  time.Time
	use tokenUse
}

// commandParts splits a shell command at its pipes and command separators.
var commandParts = regexp.MustCompile(`[|;&\n]`)

// waitsOn reports whether one part of command holds the words of one of
// waits in order, as `gh pr checks 7 --watch` holds `gh pr checks --watch`.
func waitsOn(command string, waits []string) bool {
	for _, part := range commandParts.Split(command, -1) {
		words := strings.Fields(part)
		for _, wait := range waits {
			if want := strings.Fields(wait); len(want) > 0 && inOrder(words, want) {
				return true
			}
		}
	}
	return false
}

// inOrder reports whether words holds each of want, in order, with any
// words between them.
func inOrder(words, want []string) bool {
	for _, word := range words {
		if len(want) > 0 && word == want[0] {
			want = want[1:]
		}
	}
	return len(want) == 0
}

// transcriptRead is what one pass over a transcript gathers.
type transcriptRead struct {
	first, last time.Time
	replies     []reply
	// byID finds a reply that the transcript splits over several lines.
	byID map[string]int
	// waitCommands are the commands that count as waits. waits holds when
	// each wait command started, by its tool call's ID, and spans each
	// finished wait.
	waitCommands []string
	waits        map[string]time.Time
	spans        []waitSpan
}

// costOf reads the session's transcript and prices each block in lines,
// timing waitCommands as waits. It is nil when the transcript is missing,
// unreadable or holds no time.
func costOf(transcript string, lines []hookLogLine, waitCommands []string) *transcriptCost {
	r, ok := readTranscript(transcript, waitCommands)
	if !ok {
		return nil
	}
	cost := &transcriptCost{WallMs: r.last.Sub(r.first).Milliseconds(), WaitMs: unionMs(r.spans)}
	cost.Tokens = r.tokensIn(time.Time{}, r.last)
	for i, line := range lines {
		if blocks(line) {
			cost.Fixes = append(cost.Fixes, r.fix(line, lines[i+1:]))
		}
	}
	return cost
}

// readTranscript reads the transcript at path, timing waitCommands, and
// reports whether it read whole and held a time.
func readTranscript(path string, waitCommands []string) (*transcriptRead, bool) {
	r := &transcriptRead{byID: map[string]int{}, waitCommands: waitCommands, waits: map[string]time.Time{}}
	if path == "" || eachLine(path, r.add) != nil {
		return r, false
	}
	return r, !r.first.IsZero()
}

// add reads one transcript line: its time, its reply's usage, and the
// start or end of a wait command.
func (r *transcriptRead) add(raw []byte) {
	var line replyLine
	if json.Unmarshal(raw, &line) != nil || line.Timestamp.IsZero() {
		return
	}
	r.stretch(line.Timestamp)
	r.addReply(line)
	var parts []toolPart
	_ = json.Unmarshal(line.Message.Content, &parts)
	for _, part := range parts {
		r.addWait(part, line.Timestamp)
	}
}

// stretch widens the transcript's span to hold at.
func (r *transcriptRead) stretch(at time.Time) {
	if r.first.IsZero() || at.Before(r.first) {
		r.first = at
	}
	r.last = maxTime(r.last, at)
}

// addWait starts a wait command's clock at its call and stops it at its
// result.
func (r *transcriptRead) addWait(part toolPart, at time.Time) {
	if command, _ := part.Input.Command.(string); part.Type == "tool_use" && waitsOn(command, r.waitCommands) {
		r.waits[part.ID] = at
	}
	if start, ok := r.waits[part.ToolUseID]; ok && part.Type == "tool_result" {
		r.spans = append(r.spans, waitSpan{start, at})
		delete(r.waits, part.ToolUseID)
	}
}

// addReply counts a reply's usage once, keeping the last usage of one the
// transcript split over several lines.
func (r *transcriptRead) addReply(line replyLine) {
	if line.Type != "assistant" || line.Message.Usage == nil {
		return
	}
	id, rep := line.Message.ID, reply{line.Timestamp, tokenUse(*line.Message.Usage)}
	if i, ok := r.byID[id]; ok && id != "" {
		r.replies[i] = rep
		return
	}
	r.byID[id] = len(r.replies)
	r.replies = append(r.replies, rep)
}

// fix prices block up to the next allowed run of its event and tool family
// in later, or to the transcript's end. The price stops at the next block,
// so the fixes never count a reply twice.
func (r *transcriptRead) fix(block hookLogLine, later []hookLogLine) blockFix {
	fix := blockFix{Time: block.Time, Event: block.Event, Tool: block.Tool, Checks: block.Checks}
	end := maxTime(r.last, block.Time)
	i := slices.IndexFunc(later, func(next hookLogLine) bool {
		return allows(next, block)
	})
	if i >= 0 {
		end, fix.Allowed = later[i].Time, true
	}
	end = nextBlock(later, end)
	fix.Ms = end.Sub(block.Time).Milliseconds()
	fix.Tokens = r.tokensIn(block.Time, end)
	return fix
}

// nextBlock is the time of the first block in later, if it comes before
// end, or else end.
func nextBlock(later []hookLogLine, end time.Time) time.Time {
	i := slices.IndexFunc(later, blocks)
	if i >= 0 && later[i].Time.Before(end) {
		return later[i].Time
	}
	return end
}

// tokensIn sums the replies after from, up to and at to.
func (r *transcriptRead) tokensIn(from, to time.Time) tokenUse {
	var sum tokenUse
	for _, rep := range r.replies {
		if rep.at.After(from) && !rep.at.After(to) {
			sum = sum.addUse(rep.use)
		}
	}
	return sum
}

// maxTime is the later of two times.
func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// blocks reports whether a logged event stopped Claude, which a fix then
// follows. A session start only adds context, so it has no fix.
func blocks(line hookLogLine) bool {
	return line.Blocked && line.Event != "SessionStart"
}

// toolFamily is the tool, or "edit" for any edit tool, since Claude may
// fix a blocked Write with an Edit.
func toolFamily(tool string) string {
	if slices.Contains(editTools, tool) {
		return "edit"
	}
	return tool
}

// waitSpan is how long one wait command ran, from its start to its end.
type waitSpan struct{ start, end time.Time }

// unionMs is how long the spans cover, counting an overlap once, as when
// two wait commands run side by side.
func unionMs(spans []waitSpan) int64 {
	slices.SortFunc(spans, func(a, b waitSpan) int { return a.start.Compare(b.start) })
	var total time.Duration
	var reach time.Time
	for _, s := range spans {
		start := maxTime(s.start, reach)
		if s.end.After(start) {
			total += s.end.Sub(start)
		}
		reach = maxTime(reach, s.end)
	}
	return total.Milliseconds()
}

// allows reports whether next is a run the hook judged and let through, of
// the event and tool family block stopped.
func allows(next, block hookLogLine) bool {
	return !next.Blocked && next.Error == "" && next.Event == block.Event && toolFamily(next.Tool) == toolFamily(block.Tool)
}
