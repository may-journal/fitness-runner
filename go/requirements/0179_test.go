// cspell:ignore issuecomment

package requirements

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func Test0179_1(t *testing.T) {
	cases{
		{"claim, progress and ready notes an agent left, most from past PRs", func(t *testing.T) {
			t.Parallel()
			for body, kind := range map[string]string{
				"Claude is building this now, as the second PR of a native stack.":                      "claim",
				"@dev ready for approval: branch fix/stalled-index, 1 commit, fitness green":            "ready",
				"Codex — ready for review at 9bd7ae3. The CommonJS release adapter was removed.":        "ready",
				"Rebased onto main after #167 and #176. It extends main's Main with a stand-in option.": "progress",
				"Claude rebased this onto main after #165 and force-pushed with lease.":                 "progress",
				"Claude: installed 3850634 on the phone.":                                               "progress",
			} {
				out, code, rp := judgeNote(t, body, agentNote, "")
				sees(t, out, code, 1, "a "+kind+" note repeats the PR's status, which fitness writes by itself")
				if !rp.called("gh", "-X POST", notePR+"/artifacts", "delete this comment", "issues/9/comments") {
					t.Errorf("want a reply naming the Artifacts tab after %q, got gh calls %q", body, rp.calls("gh"))
				}
			}
		}},
		{"findings and closing notes an agent left, two from past PRs", func(t *testing.T) {
			t.Parallel()
			for _, body := range []string{
				"Self-review by Claude, medium effort. I read the diff and found nothing blocking.",
				"Not needed: https://github.com/may-journal/fitness-checks/pull/375 stops the info note at its source.",
				"Building this on Linux fails: the linker cannot find a library.",
				"Pushed a fix, but 3 failures remain.",
				"Pushed one fix. The suite still fails on prose-budget.",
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
			sees(t, out, code, 1, "a ready note repeats")
		}},
		{"a progress note after a person's review and the agent's own, then after neither", func(t *testing.T) {
			t.Parallel()
			own := strings.Replace(noteReview(27, agentNote), "Please look again.", "Two notes.", 1)
			out, code, _ := judgeNote(t, "Rebased onto main.", agentNote, noteBefore(20, agentNote), response{Match: []string{"pulls/9/reviews?"}, Stdout: noteReview(25, "dev") + own})
			sees(t, out, code, 0, "Passed.")
			out, code, rp := judgeNote(t, "Rebased onto main.", agentNote, noteBefore(20, agentNote))
			sees(t, out, code, 1, "a progress note repeats")
			if !rp.called("gh", `.state != "APPROVED"`, "pulls/9/reviews?") {
				t.Errorf("want reviews without words left out, got gh calls %q", rp.calls("gh"))
			}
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
const agentNote = "json-claude-bot"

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
	comment["html_url"], comment["created_at"] = notePR+"#issuecomment-31", "2026-01-01T00:00:31Z"
	return comment
}

// noteBefore is comment id on notePR by login, posted at second id, as the
// thread read prints it.
func noteBefore(id int, login string) string {
	line, _ := json.Marshal(map[string]any{"id": id, "body": "Please look again.", "author": login, "url": notePR, "created_at": "2026-01-01T00:00:" + fmt.Sprintf("%02d", id) + "Z",
		"parent": strings.Replace(notePR, "pull", "issues", 1)})
	return string(line) + "\n"
}

// noteReview is review id of notePR by login, as noteBefore is a comment.
func noteReview(id int, login string) string {
	return strings.Replace(noteBefore(id, login), "/issues/", "/pulls/", 1)
}

// judgeNote runs comment-check on comment 31 on notePR, whose thread GitHub
// lists as thread. It answers from more first, and knows no review.
func judgeNote(t *testing.T, body, login, thread string, more ...response) (string, int, replays) {
	t.Helper()
	saved := append(more, response{Match: []string{noteThread}, Stdout: thread}, response{Match: []string{"pulls/9/reviews?"}})
	saved = append(saved, commentGitHub("")...)
	return judgeComment(t, noteEvent(body, login), saved)
}
