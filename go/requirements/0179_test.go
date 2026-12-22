// cspell:ignore issuecomment

package requirements

import (
	"encoding/json"
	"strings"
	"testing"
)

func Test0179_1(t *testing.T) {
	cases{
		{"real claim, progress and ready notes an agent left on a PR", func(t *testing.T) {
			t.Parallel()
			for body, kind := range map[string]string{
				"Claude is building this now, as the second PR of a native stack.":                        "claim",
				"@jasonvanderslice ready for approval: branch fix/stalled-index, 1 commit, fitness green": "ready",
				"Codex — ready for review at 9bd7ae3. The CommonJS release adapter was removed.":          "ready",
				"Rebased onto main after #167 and #176. It extends main's Main with a stand-in option.":   "progress",
				"Claude rebased this onto main after #165 and force-pushed with lease.":                   "progress",
				"Claude: installed 3850634 on the phone.":                                                 "progress",
			} {
				out, code, rp := judgeNote(t, body, agentNote, "")
				sees(t, out, code, 1, "a "+kind+" note belongs on the PR's status page")
				if !rp.called("gh", "-X POST", "run fitness status publish "+notePR+" --body-file status.md", notePR+"/artifacts", "issues/9/comments") {
					t.Errorf("want a reply naming the command and the Artifacts tab after %q, got gh calls %q", body, rp.calls("gh"))
				}
			}
		}},
		{"real findings and closing notes an agent left on a PR", func(t *testing.T) {
			t.Parallel()
			for _, body := range []string{
				"Self-review by `code-review` found one issue, fixed in the latest push.",
				"Not needed: https://github.com/may-journal/fitness-checks/pull/375 stops the info note at its source.",
				"Pushed 99ccf7d4, which shortens the comments. The suite still fails on prose-budget.",
				"The fix is ready for a wider test on two repos.",
			} {
				out, code, _ := judgeNote(t, body, agentNote, "")
				sees(t, out, code, 0, "Passed.")
			}
		}},
		{"a ready note after a person's comment, with an automation comment between them", func(t *testing.T) {
			t.Parallel()
			thread := noteBefore(20, "dev") + noteBefore(21, "github-actions[bot]")
			out, code, _ := judgeNote(t, readyNote, agentNote, thread)
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgeNote(t, readyNote, agentNote, thread+noteBefore(22, agentNote))
			sees(t, out, code, 1, "a ready note belongs")
		}},
		{"a ready note by a person, one on an issue, and one in a review thread", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgeNote(t, readyNote, "dev", "")
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgeComment(t, eventComment(readyNote, agentNote, "User"), commentGitHub(""))
			sees(t, out, code, 0, "Passed.")
			comment := noteEvent(readyNote, agentNote)
			pr := map[string]any{"number": 9, "title": "t", "body": ""}
			out, code, _ = commentCheck(t, "pull_request_review_comment", map[string]any{"action": "edited", "pull_request": pr, "comment": comment}, commentGitHub(""))
			sees(t, out, code, 0, "Passed.")
		}},
		{"a ready note on a PR whose thread GitHub refuses to list", func(t *testing.T) {
			t.Parallel()
			refused := response{Match: []string{noteThread}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1}
			out, code, _ := judgeComment(t, noteEvent(readyNote, agentNote), append([]response{refused}, commentGitHub("")...))
			sees(t, out, code, 1, "cannot read the comments before this ready note")
		}},
	}.run(t)
}

// agentNote is the login of the agent that leaves notes on notePR.
const agentNote = "helper-bot"

// notePR is the PR the notes are on, and noteThread the read of its comments.
const (
	notePR     = "https://github.com/may-journal/example/pull/9"
	noteThread = "issues/9/comments?per_page=100&since=1970"
)

// readyNote is a real request for review, without the person it mentions.
const readyNote = "Ready for approval: branch fix/stalled-index, 1 commit, fitness green"

// noteEvent is comment 31 on notePR with body, by login.
func noteEvent(body, login string) map[string]any {
	comment := eventComment(body, login, "User")
	comment["html_url"] = notePR + "#issuecomment-31"
	return comment
}

// noteBefore is comment id on notePR by login, as the thread read prints it.
func noteBefore(id int, login string) string {
	line, _ := json.Marshal(map[string]any{"id": id, "body": "Please look again.", "author": login, "url": notePR,
		"parent": strings.Replace(notePR, "pull", "issues", 1)})
	return string(line) + "\n"
}

// judgeNote runs comment-check on comment 31 on notePR, whose thread GitHub
// lists as thread.
func judgeNote(t *testing.T, body, login, thread string) (string, int, replays) {
	t.Helper()
	saved := append([]response{{Match: []string{noteThread}, Stdout: thread}}, commentGitHub("")...)
	return judgeComment(t, noteEvent(body, login), saved)
}
