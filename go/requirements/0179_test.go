// cspell:ignore issuecomment

package requirements

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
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
				sees(t, out, code, 1, "a "+kind+" note belongs in the PR's status, not in a comment of its own")
				if !rp.called("gh", "-X POST", "run fitness status publish "+notePR+" --body-file status.md", notePR+"/artifacts", "issues/9/comments") {
					t.Errorf("want a reply naming the command and the Artifacts tab after %q, got gh calls %q", body, rp.calls("gh"))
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
			sees(t, out, code, 1, "a ready note belongs")
		}},
		{"a progress note after a person's review and the agent's own, then after neither", func(t *testing.T) {
			t.Parallel()
			own := strings.Replace(noteReview(27, agentNote), "Please look again.", "Two notes.", 1)
			out, code, _ := judgeNote(t, "Rebased onto main.", agentNote, noteBefore(20, agentNote), response{Match: []string{"pulls/9/reviews?"}, Stdout: noteReview(25, "dev") + own})
			sees(t, out, code, 0, "Passed.")
			out, code, rp := judgeNote(t, "Rebased onto main.", agentNote, noteBefore(20, agentNote))
			sees(t, out, code, 1, "a progress note belongs")
			if !rp.called("gh", `.state != "APPROVED"`, "pulls/9/reviews?") {
				t.Errorf("want reviews without words left out, got gh calls %q", rp.calls("gh"))
			}
		}},
		{"the agent's status comment, its marker pasted by a person, quoted by the agent, and one before an answer", func(t *testing.T) {
			t.Parallel()
			marked := readyNote + "\n\n" + prartifact.Marker("status")
			out, code, _ := judgeNote(t, marked, agentNote, "")
			sees(t, out, code, 0, "it is the PR's status comment")
			out, _, _ = judgeNote(t, marked, "dev", "")
			absentText(t, out, "it is the PR's status comment")
			out, code, _ = judgeNote(t, readyNote+" "+prartifact.Marker("status")+" ends it.", agentNote, "")
			sees(t, out, code, 1, "a ready note belongs")
			status := strings.Replace(noteBefore(21, agentNote), "Please look again.", "Hi "+prartifact.Marker("status"), 1)
			out, code, _ = judgeNote(t, readyNote, agentNote, noteBefore(20, "dev")+status)
			sees(t, out, code, 0, "Passed.")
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

func Test0179_2(t *testing.T) {
	cases{
		{"an agent's PR with no status page, then one with another page alone", func(t *testing.T) {
			t.Parallel()
			for _, pages := range [][]page{nil, {{name: "review", commit: pageHead, by: agentNote}}} {
				out, code, _ := judgePage(t, agentNote, pages)
				sees(t, out, code, 1, "the PR has no status page; run fitness status publish https://github.com/"+repoPR+"/pull/1 --body-file status.md")
			}
		}},
		{"an agent's PR whose page names the head, then the commit before a push, then no commit", func(t *testing.T) {
			t.Parallel()
			out, code, rp := judgePage(t, agentNote, []page{{name: "status", commit: pageHead, by: agentNote}})
			sees(t, out, code, 0, "Passed.")
			if !rp.called("gh", "commit_oid=all") {
				t.Errorf("want pages read across every commit, got gh calls %q", rp.calls("gh"))
			}
			out, code, _ = judgePage(t, agentNote, []page{{name: "status", commit: pageOld, by: agentNote}})
			sees(t, out, code, 1, "the status page is out of date: it names fedcba9 and the head is 0123456;", "which also reruns this check")
			out, code, _ = judgePage(t, agentNote, []page{{name: "status", by: agentNote}})
			sees(t, out, code, 1, "it names no commit and the head is 0123456;")
		}},
		{"an agent's PR with a status page from each of two accounts", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgePage(t, agentNote, []page{{name: "status", commit: pageHead, by: agentNote}, {name: "status", commit: pageOld, by: "dev"}})
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgePage(t, agentNote, []page{{name: "status", commit: pageOld, by: agentNote}, {name: "status", commit: pageHead, by: "dev"}})
			sees(t, out, code, 1, "the status page is out of date")
		}},
		{"an agent's PR with no status page, opened before the check's release, at it, after it and before any", func(t *testing.T) {
			t.Parallel()
			for _, c := range []struct {
				times []string
				code  int
			}{{[]string{"2027-01-03T00:00:00Z"}, 0}, {[]string{pageOpened}, 0}, {[]string{"2027-01-03T00:00:00Z", pageReleased}, 1}, {nil, 0}} {
				_, code, rp := judgePage(t, agentNote, nil, releasesOn(c.times...))
				if code != c.code || !rp.called("gh", "releases?") {
					t.Errorf("want exit %d for releases at %q, got %d", c.code, c.times, code)
				}
			}
			entry, err := os.ReadFile("../../changelog/2026-12-21-1900-status-notes.md")
			mustDo(t, err)
			if !strings.HasPrefix(string(entry), "### 2026.12.21.1900\n") {
				t.Errorf("want this check's changelog entry under the heading it looks for, got %.40q", entry)
			}
		}},
		{"a sweep of open PRs, with an agent's new PR that has no status page", func(t *testing.T) {
			t.Parallel()
			open := printed(t, map[string]any{"number": 1, "title": "test(app): add one file", "body": prPR(11), "author": agentNote, "created_at": pageOpened})
			saved := append([]response{{Match: []string{"created_at", "pulls?state=open"}, Stdout: open}}, pageAnswers(t, nil)...)
			rp := standIn(t, map[string][]response{"gh": saved})
			env := actionsEvent(t, "workflow_dispatch", map[string]any{})
			out, code := fitness(t, example(t, "happyRepo", nil), append(rp.env, env...), "pr-check")
			sees(t, out, code, 1, "the PR has no status page")
		}},
		{"an agent's PR with no status page, when the releases cannot be listed", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgePage(t, agentNote, nil, response{Match: []string{"releases?"}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1})
			sees(t, out, code, 1, "cannot tell when the page check was released")
		}},
		{"PRs by a person, one whose name ends in bot, an app, Dependabot and the release automation, with no status page", func(t *testing.T) {
			t.Parallel()
			for _, author := range []string{"dev", "abbot", "renovate[bot]", "dependabot[bot]", "may-journal-automation[bot]"} {
				out, code, rp := judgePage(t, author, nil)
				sees(t, out, code, 0, "Passed.")
				if rp.called("gh", "/artifacts") {
					t.Errorf("want no page read for %s, got gh calls %q", author, rp.calls("gh"))
				}
			}
		}},
		{"an agent's PR in a repo without artifacts, with no comment standing in, a current one and an old one", func(t *testing.T) {
			t.Parallel()
			refused := response{Match: []string{pagePull + "/artifacts"}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1}
			out, code, _ := judgePage(t, agentNote, nil, refused, standInPage("", ""))
			sees(t, out, code, 0, "cannot read the PR's status page")
			out, code, _ = judgePage(t, agentNote, nil, refused, standInPage(agentNote, pageHead))
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgePage(t, agentNote, nil, refused, standInPage(agentNote, pageOld))
			sees(t, out, code, 1, "it names no commit")
			moved := printed(t, []map[string]any{{"id": 9, "body": prartifact.Moved + notePR + "/artifacts/3\n\n" + prartifact.Marker("status"), "user": map[string]any{"login": agentNote}}})
			out, code, _ = judgePage(t, agentNote, nil, refused, response{Match: []string{"issues/1/comments"}, Stdout: moved})
			sees(t, out, code, 0, "cannot read the PR's status page")
		}},
	}.run(t)
}

func Test0179_3(t *testing.T) {
	cases{
		{"an agent's PR whose status page is long, asks a question or shortens a link", func(t *testing.T) {
			t.Parallel()
			for body, want := range map[string]string{
				strings.Repeat("The parser reads tabs. ", 40):               "status page: (comment): ",
				"Should the parser read tabs?":                              "status page: line 1 asks a question",
				"Review order: 3 of 5 in fitness-runner. Merge after #499.": `499" is a short reference; write its full https:// link`,
				"See [the notes](docs/notes.md).":                           `the link target "docs/notes.md" is no full link`,
			} {
				out, code, _ := judgePage(t, agentNote, []page{{name: "status", commit: pageHead, by: agentNote, body: body}})
				sees(t, out, code, 1, want)
			}
		}},
		{"an agent's PR whose published page adds a table, then asks on its first line", func(t *testing.T) {
			t.Parallel()
			header := "| Head commit | Agent | State | Updated |\n| --- | --- | --- | --- |\n| `0123456` | Claude | building | 2027-01-02 10:00 UTC |\n\n"
			out, code, _ := judgePage(t, agentNote, []page{{name: "status", commit: pageHead, by: agentNote, body: header + "| Test | Result |\n| --- | --- |\n| Parser | passes |"}})
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgePage(t, agentNote, []page{{name: "status", commit: pageHead, by: agentNote, body: header + "Should the parser read tabs?"}})
			sees(t, out, code, 1, "status page: line 1 asks a question")
			note := "Status by Claude: building at commit " + pageHead + ".\n\n## Status\n\nShould the parser read tabs?\n\n" + prartifact.Marker("status")
			comment := printed(t, []map[string]any{{"id": 9, "body": note, "user": map[string]any{"login": agentNote}}})
			out, code, _ = judgePage(t, agentNote, nil, response{Match: []string{pagePull + "/artifacts"}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1}, response{Match: []string{"issues/1/comments"}, Stdout: comment})
			sees(t, out, code, 1, "status page: line 1 asks a question")
		}},
		{"an agent's PR whose status page shows a question mark and a reference as code", func(t *testing.T) {
			t.Parallel()
			body := "The route `/list?page=2` works, and `#12` stays as text."
			out, code, _ := judgePage(t, agentNote, []page{{name: "status", commit: pageHead, by: agentNote, body: body}})
			sees(t, out, code, 0, "Passed.")
		}},
	}.run(t)
}

// pageOld is the commit before pageHead, and pagePull the REST path of the PR
// that holds the pages.
const (
	pageOld  = "fedcba9876543210fedcba9876543210fedcba98"
	pagePull = "repos/" + repoPR + "/pulls/1"
)

// pageOpened is when PR 1 was opened, a day after pageReleased, when the
// release that carries the check came out.
const (
	pageOpened   = "2027-01-02T00:00:00Z"
	pageReleased = "2027-01-01T00:00:00Z"
)

// releasesOn is GitHub listing the releases whose notes hold this check's
// changelog heading, one published at each time.
func releasesOn(times ...string) response {
	return response{Match: []string{"repos/may-journal/fitness-runner/releases?", "### 2026.12.21.1900"}, Stdout: strings.Join(times, "\n") + "\n"}
}

// goodPage is the text of the first status page a PR held.
const goodPage = "The command publishes this page. Its docs and its test come next."

// page is one artifact on PR 1, published by the account by. An empty body is
// goodPage.
type page struct{ name, commit, by, body string }

// pagesOn is GitHub's answers for pages, each updated a day after the one
// before it. The list leaves out each body, and a read of one page holds it.
func pagesOn(t *testing.T, pages []page) []response {
	t.Helper()
	var reads []response
	list := []map[string]any{}
	for i, p := range pages {
		one := map[string]any{"number": i + 1, "name": p.name, "commit_oid": p.commit,
			"creator": map[string]any{"login": p.by}, "updated_at": "2026-01-0" + itoa(i+1) + "T00:00:00Z"}
		list = append(list, maps.Clone(one))
		one["body"] = cmp.Or(p.body, goodPage)
		reads = append(reads, response{Match: []string{pagePull + "/artifacts/" + itoa(i+1) + "?"}, Stdout: printed(t, one)})
	}
	return append(reads, response{Match: []string{pagePull + "/artifacts?"}, Stdout: printed(t, list)})
}

// printed is v as gh prints it.
func printed(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v)
	mustDo(t, err)
	return string(out) + "\n"
}

// standInPage is GitHub listing PR 1's comments. With a login, that account's
// comment stands in for the status page and names commit.
func standInPage(login, commit string) response {
	comments := []map[string]any{}
	if login != "" {
		body := goodPage + " See https://github.com/" + repoPR + "/commit/" + commit + "\n\n" + prartifact.Marker("status")
		comments = append(comments, map[string]any{"id": 9, "body": body, "user": map[string]any{"login": login}})
	}
	out, _ := json.Marshal(comments)
	return response{Match: []string{"issues/1/comments"}, Stdout: string(out)}
}

// judgePage runs pr-check on a ready PR 1 by author that holds pages, GitHub
// answering from saved first.
func judgePage(t *testing.T, author string, pages []page, saved ...response) (string, int, replays) {
	t.Helper()
	title, body := "test(app): add one file", prPR(11)
	live := printed(t, map[string]any{"number": 1, "title": title, "body": body, "author": author, "created_at": pageOpened})
	saved = append(saved, response{Match: []string{"title, body", pagePull}, Stdout: live})
	return rerunPR(t, title, body, append(saved, pageAnswers(t, pages)...)...)
}

// pageAnswers is GitHub's answers for all that pr-check reads of PR 1 but its
// own text. The PR holds pages.
func pageAnswers(t *testing.T, pages []page) []response {
	t.Helper()
	saved := append(pagesOn(t, pages), releasesOn(pageReleased), response{Match: []string{"releases?"}})
	return append(saved,
		issuePR(t, 11, planPR("- [x] Write the tests."), "Plan"), noChangelogPR,
		response{Match: []string{"base: .base.ref"}, Stdout: `{"base":"main","default":"main"}`},
		response{Match: []string{"api " + pagePull}, Stdout: pageLook.Stdout})
}

func Test0179_4(t *testing.T) {
	cases{
		{"a PR whose head has a pr-check failed, another PR's findings and a failed test", func(t *testing.T) {
			t.Parallel()
			rp := failedJobs(t, "failed\t501\tpr-check\nfailed\t502\tfitness\nfailed\t503\tspeed\n", response{Match: []string{"-X POST", "/rerun"}})
			out, code := statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3", "rerunning the failed pr-check (jobs: 1)")
			if rp.count("gh", "-X POST", "/rerun") != 1 || !rp.called("gh", "-X POST", "actions/jobs/501/rerun") {
				t.Errorf("want job 501 alone rerun, got gh calls %q", rp.calls("gh"))
			}
		}},
		{"a PR whose head has no failed job", func(t *testing.T) {
			t.Parallel()
			rp := failedJobs(t, "")
			out, code := statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			absentText(t, out, "rerun")
			if rp.called("gh", "/rerun") {
				t.Errorf("want nothing rerun, got gh calls %q", rp.calls("gh"))
			}
		}},
		{"a PR whose pr-check failed twice at its head, then one whose second run passed", func(t *testing.T) {
			t.Parallel()
			found := response{Match: []string{"check-runs/504/annotations"}, Stdout: "found\n"}
			rp := failedJobs(t, "failed\t504\tpr-check\nfailed\t501\tpr-check\n", found, response{Match: []string{"-X POST", "/rerun"}})
			out, code := statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, "(jobs: 1)")
			if !rp.called("gh", "-X POST", "actions/jobs/504/rerun") || rp.called("gh", "jobs/501/rerun") {
				t.Errorf("want the newest failure alone rerun, got gh calls %q", rp.calls("gh"))
			}
			rp = failedJobs(t, "done\t504\tpr-check\nfailed\t501\tpr-check\n")
			out, code = statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			absentText(t, out, "rerun")
		}},
		{"a PR whose pr-check still runs", func(t *testing.T) {
			t.Parallel()
			rp := failedJobs(t, "failed\t501\tpr-check\nrunning\t504\tpr-check\nrunning\t505\tspeed\n")
			out, code := statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, "may have read the old page: pr-check; if pr-check fails there, publish again")
			if rp.called("gh", "/rerun") {
				t.Errorf("want nothing rerun, got gh calls %q", rp.calls("gh"))
			}
		}},
		{"a token that may not rerun a job", func(t *testing.T) {
			t.Parallel()
			rp := failedJobs(t, "failed\t501\tpr-check\n", response{Match: []string{"-X POST", "/rerun"}, Stderr: "gh: Resource not accessible (HTTP 403)", Exit: 1})
			out, code := statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3", "the page is published", "run gh api -X POST repos/"+repoPR+"/actions/jobs/501/rerun")
		}},
	}.run(t)
}

// failedJobs is GitHub taking pagePR's status page, listing jobs at its head. Job 501 alone holds a pr-check finding on pagePR.
func failedJobs(t *testing.T, jobs string, saved ...response) replays {
	t.Helper()
	saved = append(saved, takesComment,
		response{Match: []string{"commits/" + pageHead + "/check-runs", `.conclusion == "failure"`}, Stdout: jobs},
		response{Match: []string{"check-runs/501/annotations", `startswith("pr-check: #7:")`}, Stdout: "found\n"},
		response{Match: []string{"/annotations"}},
		response{Match: []string{putStatus}, Stdout: `{"number":3}`}, pageLook)
	return standIn(t, map[string][]response{"gh": append(saved, pageNoComment...)})
}
