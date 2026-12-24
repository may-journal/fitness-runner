// cspell:ignore issuecomment

package requirements

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func Test0179_1(t *testing.T) {
	cases{
		{"an agent's comments on a PR where no person spoke", func(t *testing.T) {
			t.Parallel()
			for _, body := range []string{readyNote, "Not needed: another PR stops the info note at its source."} {
				out, code, rp := judgeNote(t, body, agentNote, "")
				sees(t, out, code, 1, "an agent comments on a PR only to answer a person")
				if !rp.called("gh", "-X POST", "delete this comment", "review thread", "PR body", "issues/9/comments") {
					t.Errorf("want a reply saying where to write instead, got gh calls %q", rp.calls("gh"))
				}
			}
		}},
		{"an agent's answer to a person's comment with an app's between them, then its second in a row", func(t *testing.T) {
			t.Parallel()
			thread := noteBefore(20, "dev") + noteBefore(21, "github-actions[bot]")
			out, code, _ := judgeNote(t, readyNote, agentNote, thread)
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgeNote(t, readyNote, agentNote, thread+noteBefore(22, agentNote))
			sees(t, out, code, 1, "an agent comments on a PR only to answer a person")
		}},
		{"one agent's answer to a person, then another agent's comment after it", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgeNote(t, readyNote, otherAgent, noteBefore(20, "dev"))
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgeNote(t, readyNote, otherAgent, noteBefore(20, "dev")+noteBefore(21, agentNote))
			sees(t, out, code, 1, "an agent comments on a PR only to answer a person")
		}},
		{"an agent's comment after a listed app's answer to a person", func(t *testing.T) {
			t.Parallel()
			listed := map[string]string{".fitnessrc.json": `{"agentAccounts": ["` + agentNote + `", "helper[bot]"]}` + "\n"}
			out, code, _ := tryPost(t, listed, "gh pr comment 9 --body Fine.", noteBefore(20, "dev")+noteBefore(21, "helper[bot]"))
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "no person commented or reviewed last")
		}},
		{"an agent's comment after another agent's review alone", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgeNote(t, readyNote, agentNote, "", response{Match: []string{noteReviews}, Stdout: noteReview(25, otherAgent)})
			sees(t, out, code, 1, "an agent comments on a PR only to answer a person")
		}},
		{"an agent's comment after a person's review and its own review", func(t *testing.T) {
			t.Parallel()
			own := strings.Replace(noteReview(27, agentNote), "Please look again.", "Two notes.", 1)
			out, code, _ := judgeNote(t, readyNote, agentNote, noteBefore(20, agentNote), response{Match: []string{noteReviews}, Stdout: noteReview(25, "dev") + own})
			sees(t, out, code, 0, "Passed.")
		}},
		{"an agent's comment after an app's alone", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgeNote(t, readyNote, agentNote, noteBefore(20, "dependabot[bot]"))
			sees(t, out, code, 1, "an agent comments on a PR only to answer a person")
		}},
		{"a person's comment on a PR, then the agent's on an issue and in a review thread", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgeNote(t, readyNote, "dev", "")
			sees(t, out, code, 0, "Passed.")
			issue := map[string]any{"number": 9, "title": "t", "body": ""}
			onIssue := map[string]any{"action": "created", "issue": issue, "comment": eventComment(readyNote, agentNote, "User")}
			out, code, _ = commentCheckIn(t, namesAgent, "issue_comment", onIssue, commentGitHub(""))
			sees(t, out, code, 0, "Passed.")
			inThread := map[string]any{"action": "edited", "pull_request": issue, "comment": noteEvent(readyNote, agentNote)}
			out, code, _ = commentCheckIn(t, namesAgent, "pull_request_review_comment", inThread, commentGitHub(""))
			sees(t, out, code, 0, "Passed.")
		}},
		{"an agent's comment on a PR whose thread GitHub refuses to list", func(t *testing.T) {
			t.Parallel()
			refused := response{Match: []string{noteThread}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1}
			out, code, _ := judgeNote(t, readyNote, agentNote, "", refused)
			sees(t, out, code, 1, "cannot read who spoke before this comment")
		}},
	}.run(t)
}

func Test0179_2(t *testing.T) {
	cases{
		{"a PR where the agent spoke last", func(t *testing.T) {
			t.Parallel()
			for _, command := range []string{
				"gh pr comment 9 --body Fine.",
				"gh pr comment " + notePR + " --body Fine.",
				"gh pr comment --body Fine.",
				"gh pr comment fix/notes -b Fine.",
				"gh pr close 9 --comment Fine.",
				"gh issue comment 9 --body Fine.",
				"gh issue close 9 -c Fine.",
				"gh api repos/may-journal/example/issues/9/comments -f body=Fine.",
				"gh api repos/{owner}/{repo}/issues/9/comments -f body=Fine.",
				"gh api graphql -f query='" + addComment + "' -f id=PR_9 -f body=Fine.",
				"cd /tmp && gh pr comment 9 -R may-journal/example --body Fine.",
				"gh pr comment 9 --edit-last --create-if-none --body Fine.",
				"gh pr comment --attach shot.png 9 --body Fine.",
				"gh pr comment --body Fine. 2>&1",
				"gh pr comment --body Fine. > /dev/null",
			} {
				t.Run(command, func(t *testing.T) {
					out, code, _ := tryPost(t, namesAgent, command, noteBefore(20, "dev")+noteBefore(21, agentNote))
					sees(t, out, code, 0, `"permissionDecision":"deny"`, "no person commented or reviewed last", "review thread", "PR body")
				})
			}
		}},
		{"a PR where another agent spoke last, and one where a person did", func(t *testing.T) {
			t.Parallel()
			second := response{Match: []string{noteLogin}, Stdout: otherAgent + "\n"}
			out, code, _ := tryPost(t, namesAgents, "gh pr comment 9 --body Fine.", noteBefore(20, "dev")+noteBefore(21, agentNote), second)
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "no person commented or reviewed last")
			out, code, _ = tryPost(t, namesAgents, "gh pr comment 9 --body Fine.", noteBefore(20, "dev"), second)
			silentPass(t, out, code)
		}},
		{"a PR where a person spoke last", func(t *testing.T) {
			t.Parallel()
			out, code, _ := tryPost(t, namesAgent, "gh pr comment 9 --body Fine.", noteBefore(20, agentNote)+noteBefore(21, "dev")+noteBefore(22, "github-actions[bot]"))
			silentPass(t, out, code)
			out, code, _ = tryPost(t, namesAgent, "gh pr comment 9 --body Fine.", noteBefore(20, agentNote), response{Match: []string{noteReviews}, Stdout: noteReview(25, "dev")})
			silentPass(t, out, code)
		}},
		{"a review comment, an issue comment, an edit, and a PR read", func(t *testing.T) {
			t.Parallel()
			for _, command := range []string{
				"gh api repos/may-journal/example/pulls/9/comments/3/replies -f body=Fine.",
				"gh pr review 9 --comment --body Fine.",
				"gh api -X PATCH repos/may-journal/example/issues/comments/31 -f body=Fine.",
				"gh pr comment 9 --edit-last --body Fine.",
				"gh issue comment 8 --body Fine.",
				"gh pr view 9",
			} {
				t.Run(command, func(t *testing.T) {
					out, code, _ := tryPost(t, namesAgent, command, "")
					silentPass(t, out, code)
				})
			}
		}},
		{"a person who spoke last, and one command that answers twice", func(t *testing.T) {
			t.Parallel()
			out, code, _ := tryPost(t, namesAgent, "gh pr comment 9 -b One. && gh pr comment "+notePR+" -b Two.", noteBefore(20, "dev"))
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "this command comments on the PR more than once")
		}},
		{"a PR the shell names as the command runs", func(t *testing.T) {
			t.Parallel()
			out, code, _ := tryPost(t, namesAgent, "for n in 9; do gh pr comment $n --body Fine.; done", "")
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "can't tell which PR", "write its number")
		}},
		{"GitHub refusing a read, then hanging", func(t *testing.T) {
			t.Parallel()
			refused := response{Match: []string{noteThread}, Stderr: "gh: Bad Gateway (HTTP 502)", Exit: 1}
			out, code, _ := tryPost(t, namesAgent, "gh pr comment 9 --body Fine.", "", refused)
			letsThrough(t, out, code)
			hung := response{Match: []string{noteThread}, Wait: 60}
			out, code, _ = tryPost(t, namesAgent, "gh pr comment 9 --body Fine.", "", hung)
			letsThrough(t, out, code)
			out, code, _ = tryPost(t, namesAgent, `gh pr comment 9 -R "$REPO" --body Fine.`, "")
			letsThrough(t, out, code)
		}},
		{"an org policy GitHub does not give", func(t *testing.T) {
			t.Parallel()
			refused := response{Match: []string{notePolicy}, Stderr: "gh: Bad Gateway (HTTP 502)", Exit: 1}
			out, code, _ := tryPost(t, nil, "gh pr comment 9 --body Fine.", "", refused)
			letsThrough(t, out, code)
			for _, unread := range []response{refused, {Match: []string{notePolicy}, Wait: 60}} {
				out, code, _ = tryPost(t, namesAgent, "gh pr comment 9 --body Fine.", noteBefore(20, agentNote), unread)
				sees(t, out, code, 0, `"permissionDecision":"deny"`, "no person commented or reviewed last")
			}
			other := response{Match: []string{noteLogin}, Stdout: otherAgent + "\n"}
			out, code, _ = tryPost(t, namesAgent, "gh pr comment 9 --body Fine.", noteBefore(20, "dev"), refused, other)
			letsThrough(t, out, code)
		}},
	}.run(t)
}

func Test0179_3(t *testing.T) {
	cases{
		{"gh logged in as a person, and a person who spoke last", func(t *testing.T) {
			t.Parallel()
			person := response{Match: []string{noteLogin}, Stdout: "dev\n"}
			out, code, _ := tryPost(t, namesAgents, "gh pr comment 9 --body Fine.", noteBefore(20, "dev"), person)
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "gh posts as dev, which agentAccounts does not list ("+agentNote+", Codex-Helper)")
		}},
		{"a command that picks its own account", func(t *testing.T) {
			t.Parallel()
			other := response{Match: []string{noteLogin}, Stdout: "dev\n", Token: "made-up"}
			out, code, _ := tryPost(t, namesAgent, "GH_TOKEN=made-up gh pr comment 9 --body Fine.", noteBefore(20, "dev"), other)
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "gh posts as dev")
			absentText(t, out, "made-up")
			out, code, _ = tryPost(t, namesAgent, "export GH_TOKEN=made-up; gh pr comment 9 --body Fine.", noteBefore(20, "dev"), other)
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "gh posts as dev")
			for _, command := range []string{
				`GH_TOKEN="$T" gh pr comment 9 --body Fine.`,
				"env -u GH_TOKEN gh pr comment 9 --body Fine.",
				"unset GH_TOKEN; gh pr comment 9 --body Fine.",
				"gh auth switch --user dev && gh pr comment 9 --body Fine.",
			} {
				out, code, _ = tryPost(t, namesAgent, command, noteBefore(20, "dev"))
				letsThrough(t, out, code)
			}
		}},
		{"a token for an earlier call, and one the comment only mentions", func(t *testing.T) {
			t.Parallel()
			other := response{Match: []string{noteLogin}, Stdout: "dev\n", Token: "made-up"}
			for _, command := range []string{"GH_TOKEN=made-up gh pr view 9; gh pr comment 9 --body Fine.", "gh pr comment 9 --body 'GH_TOKEN=made-up is fine.'"} {
				out, code, _ := tryPost(t, namesAgent, command, noteBefore(20, "dev"), other)
				silentPass(t, out, code)
			}
		}},
	}.run(t)
}

func Test0179_4(t *testing.T) {
	cases{
		{"a repo that lists no agent account", func(t *testing.T) {
			t.Parallel()
			for _, files := range []map[string]string{nil, {".fitnessrc.json": `{"agentAccounts": []}` + "\n"}} {
				out, code, rp := tryPost(t, files, "gh pr comment 9 --body Fine.", "")
				silentPass(t, out, code)
				if rp.called("gh", noteThread) || rp.called("gh", noteLogin) {
					t.Errorf("want no read of the PR with the rule off, got gh calls %q", rp.calls("gh"))
				}
				comment := map[string]any{"action": "created", "issue": map[string]any{"number": 9, "title": "t", "body": ""}, "comment": noteEvent(readyNote, agentNote)}
				out, code, _ = commentCheckIn(t, files, "issue_comment", comment, commentGitHub(""))
				sees(t, out, code, 0, "Passed.")
			}
		}},
		{"an org policy and a repo that each list an agent account", func(t *testing.T) {
			t.Parallel()
			repo, env, _ := orgRepo(t, "org-agents", `{"agentAccounts": ["Codex-Helper", "JSON-claude-bot"]}`, `{"agentAccounts": ["`+agentNote+`"]}`)
			var view configView
			stdoutWith(t, repo, env, &view, "config", "--json")
			seesEntry(t, view.Settings, configSetting{Key: "agentAccounts", Value: []any{agentNote, "Codex-Helper"}, Source: "org policy and file"})
			policy := response{Match: []string{notePolicy}, Stdout: `{"agentAccounts": ["` + agentNote + `"]}`}
			own := map[string]string{".fitnessrc.json": `{"agentAccounts": ["` + otherAgent + `"]}` + "\n"}
			for _, files := range []map[string]string{nil, own} {
				for _, from := range []string{"", "cd /tmp && "} {
					out, code, _ := tryPost(t, files, from+"gh pr comment "+notePR+" --body Fine.", noteBefore(20, "dev")+noteBefore(21, agentNote), policy)
					sees(t, out, code, 0, `"permissionDecision":"deny"`, "no person commented or reviewed last")
				}
			}
		}},
	}.run(t)
}

func Test0179_5(t *testing.T) {
	cases{
		{"a bare login, a blank entry and a login listed twice", func(t *testing.T) {
			t.Parallel()
			for value, want := range map[string]string{
				`"` + agentNote + `"`:                      `agentAccounts must be a list of GitHub logins, such as ["your-agent"]`,
				`["` + agentNote + `", " "]`:               "agentAccounts holds a blank entry",
				`["` + agentNote + `", "JSON-Claude-Bot"]`: "agentAccounts lists JSON-Claude-Bot twice",
			} {
				out, code := fitness(t, example(t, "happyRepo", map[string]string{".fitnessrc.json": `{"agentAccounts": ` + value + "}\n"}), nil, "--all")
				sees(t, out, code, 1, ".fitnessrc.json: "+want)
				repo, env, org := orgRepo(t, "org-malformed", `{}`, `{"agentAccounts": `+value+`}`)
				out, code = fitness(t, repo, env, "--all")
				sees(t, out, code, 1, org+"/.github/fitness-policy.json: "+want)
			}
		}},
	}.run(t)
}

// agentNote is the login of the agent that comments on notePR.
const agentNote = "json-claude-bot"

// namesAgent is a repo config that turns the rule on for agentNote.
var namesAgent = map[string]string{".fitnessrc.json": `{"agentAccounts": ["` + agentNote + `"]}` + "\n"}

// otherAgent is a second agent's login, and namesAgents a repo config that
// lists both, one in another case than GitHub writes it.
const otherAgent = "codex-helper"

var namesAgents = map[string]string{".fitnessrc.json": `{"agentAccounts": ["` + agentNote + `", "Codex-Helper"]}` + "\n"}

// notePR is the PR the comments are on. The others match the reads of its
// comments, its reviews, the login gh posts as and the org policy.
const (
	notePR      = "https://github.com/may-journal/example/pull/9"
	noteThread  = "issues/9/comments?per_page=100&since=1970"
	noteReviews = "pulls/9/reviews?"
	noteLogin   = "api user"
	notePolicy  = "repos/may-journal/.github/contents/fitness-policy.json"
)

// readyNote is a real request for review, without the person it mentions.
const readyNote = "Ready for approval: branch fix/stalled-index, 1 commit, fitness green"

// addComment is the mutation that comments on a PR or an issue.
const addComment = `mutation($id: ID!, $body: String!) { addComment(input: {subjectId: $id, body: $body}) { clientMutationId } }`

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
	saved := append(more, response{Match: []string{noteThread}, Stdout: thread}, response{Match: []string{noteReviews}})
	event := map[string]any{"action": "created", "issue": map[string]any{"number": 9, "title": "t", "body": ""}, "comment": noteEvent(body, login)}
	return commentCheckIn(t, namesAgents, "issue_comment", event, append(saved, commentGitHub("")...))
}

// tryPost sends the hook Claude's command from a checkout of notePR's repo
// with files. gh is logged in as the agent, issue 8 is no PR, and GitHub
// answers from more first.
func tryPost(t *testing.T, files map[string]string, command, thread string, more ...response) (string, int, replays) {
	t.Helper()
	repo := example(t, "happyRepo", files)
	git(t, repo, "remote", "add", "origin", "https://github.com/may-journal/example.git")
	rp := standIn(t, map[string][]response{"gh": append(more,
		response{Match: []string{noteLogin}, Stdout: agentNote + "\n"},
		response{Match: []string{noteThread}, Stdout: thread},
		response{Match: []string{noteReviews}},
		response{Match: []string{"pr view --json number"}, Stdout: "9\n"},
		response{Match: []string{"pr view fix/notes "}, Stdout: "9\n"},
		response{Match: []string{"graphql", "PR_9"}, Stdout: "may-journal/example 9\n"},
		response{Match: []string{notePolicy}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1},
		response{Match: []string{"contents/.fitnessrc.json"}, Stdout: files[".fitnessrc.json"]},
		response{Match: []string{"repos/may-journal/example/issues/9"}, Stdout: "true\n"},
		response{Match: []string{"repos/may-journal/example/issues/8"}, Stdout: "false\n"},
	)})
	event := bashEvent(command)
	event["cwd"] = repo
	raw, err := json.Marshal(event)
	mustDo(t, err)
	cmd := exec.Command(filepath.Join(installOnly(t), "fitness"), "claude-hook")
	cmd.Dir, cmd.Env, cmd.Stdin = repo, append(hookEnv(t, t.TempDir()), rp.env...), strings.NewReader(string(raw))
	out, _ := cmd.Output()
	onlyJSON(t, string(out))
	return string(out), cmd.ProcessState.ExitCode(), rp
}

// letsThrough asserts the hook let the post through with a warning.
func letsThrough(t *testing.T, out string, code int) {
	t.Helper()
	sees(t, out, code, 0, `"systemMessage"`, `"additionalContext"`, "so this comment posts unchecked")
	absentText(t, out, "permissionDecision")
}
