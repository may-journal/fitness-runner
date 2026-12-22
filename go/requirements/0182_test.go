package requirements

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

func Test0182_1(t *testing.T) {
	cases{
		{"a PR with settled and open findings, whose summary looks like a findings section", func(t *testing.T) {
			t.Parallel()
			page, rp := reviewPublished(t, reviewThreads, "--commit="+reviewCommit)
			opening := "Reviewed commit: [`fedcba9`](https://github.com/" + repoPR + "/commit/" + reviewCommit + ")\n\n## Findings\n\n- Fixed: "
			if !strings.HasPrefix(page, opening) || !rp.called("gh", putReview, `"commit_oid":"`+reviewCommit+`"`) {
				t.Errorf("want the page to open with %q, got %q", opening, page)
			}
			for link, want := range map[string]string{
				"r1": "- Fixed: `a.go` line 4, Important: resolved alone.\n",
				"r2": "- Fixed: `a.go`, Nit: said to be fixed.\n",
				"r3": "- Answered: `a.go` line 4, Nit: kept.\n",
				"r4": "- Answered: `a.go` line 4, Nit: kept and resolved.\n",
				"r5": "- Open: `a.go` line 4, Important: nobody replied.\n",
				"r6": "- Open: `a.go` line 4, Important: only an app replied.\n",
				"r7": "- Open: `a.go` line 4, Important: the reviewer asked again.\n",
				"r8": "- Open: `a.go` line 4, a &lt;!-- b" + strings.Repeat("é", 111) + "…\n",
				"r9": "- Fixed: `a.go` line 4, Nit: an app's own PR.\n",
			} {
				if !strings.Contains(page, want+"  "+reviewLink(link)+"\n") {
					t.Errorf("want %q over the link to %s in:\n%s", want, link, page)
				}
			}
			reviewWritesOnly(t, rp, putReview)
		}},
		{"a PR with no finding and no summary, at its head commit", func(t *testing.T) {
			t.Parallel()
			page, _ := reviewPublished(t, "")
			if !strings.Contains(page, "/commit/"+pageHead+")\n\n## Findings\n\nNo inline findings.\n") {
				t.Errorf("want a page with no finding at the head commit, got %q", page)
			}
		}},
		{"a published page or its comment, refreshed without a summary file", func(t *testing.T) {
			t.Parallel()
			old, _ := reviewPublished(t, reviewThread("r1", false, "Nit: a."), "--commit="+reviewCommit)
			comment, err := json.Marshal([]map[string]any{{"id": 9, "body": old + "\n" + prartifact.Marker("review"), "user": map[string]string{"login": "author"}}})
			mustDo(t, err)
			for name, saved := range map[string][]response{
				"page": reviewListed(t, old), "comment": {{Match: []string{"--paginate repos/" + repoPR + "/issues/7/comments"}, Stdout: string(comment)}},
			} {
				rp := reviewGitHub(t, reviewThread("r1", true, "Nit: a."), saved...)
				out, code := fitness(t, example(t, "happyRepo", nil), rp.env, "review", "publish", pagePR.URL())
				if page := reviewSent(t, rp); code != 0 || page != strings.Replace(old, "- Open: `a.go` line", "- Fixed: `a.go` line", 1) || !strings.HasSuffix(page, "\n\n## Summary\n\n"+reviewText) {
					t.Errorf("%s: want only the finding's state changed from %q, got %q:\n%s", name, old, page, out)
				}
			}
		}},
		{"a command line with no PR, a short commit or an empty file", func(t *testing.T) {
			t.Parallel()
			rp := reviewGitHub(t, "")
			repo := example(t, "happyRepo", map[string]string{"blank.md": "\n"})
			for want, args := range map[string][]string{
				"say what to do: publish": {},
				"name one PR":             {"publish"},
				"a full commit ID":        {"publish", pagePR.URL(), "--commit=fedcba9"},
				"blank.md is empty":       {"publish", pagePR.URL(), "--body-file=blank.md"},
				"not defined":             {"publish", "7", "--state=done"},
			} {
				out, code := fitness(t, repo, rp.env, append([]string{"review"}, args...)...)
				if code == 0 || !strings.Contains(out, want) {
					t.Errorf("review %q: exit %d, want %q in:\n%s", args, code, want, out)
				}
			}
			if calls := rp.calls("gh"); len(calls) > 0 {
				t.Errorf("want no GitHub call, got %q", calls)
			}
		}},
		{"a PR whose review threads cannot be read", func(t *testing.T) {
			t.Parallel()
			rp := reviewGitHub(t, "", response{Match: []string{"reviewThreads"}, Stderr: "gh: Something went wrong\n", Exit: 1})
			out, code := fitness(t, example(t, "happyRepo", nil), rp.env, "review", "publish", pagePR.URL())
			sees(t, out, code, 1, "reading the review threads on "+pagePR.URL())
			reviewWritesOnly(t, rp, "none")
		}},
	}.run(t)
}

func Test0182_2(t *testing.T) {
	cases{
		{"an agent's page published with one open finding beside a stranger's, then again once it is fixed", func(t *testing.T) {
			t.Parallel()
			finding := reviewThread("r1", false, "Important: this fails.")
			body, _ := reviewPublished(t, finding)
			stranger := page{name: "review", by: "stranger", body: strings.ReplaceAll(body, "_r1", "_r9")}
			out, code, _ := judgeReview(t, agentNote, []page{reviewStatus, {name: "review", by: agentNote, body: body}, stranger})
			sees(t, out, code, 1, "the review page lists an open finding: "+pagePR.URL()+`\#discussion\_r1`, "1 findings", "fitness review publish 1")
			body, _ = reviewPublished(t, strings.Replace(finding, `"resolved":false`, `"resolved":true`, 1))
			out, code, _ = judgeReview(t, agentNote, []page{reviewStatus, {name: "review", by: agentNote, body: body}, stranger})
			sees(t, out, code, 0, "Passed.")
		}},
		{"a repo without artifacts, where the agent's comment or a stranger's lists the open finding", func(t *testing.T) {
			t.Parallel()
			body, _ := reviewPublished(t, reviewThread("r1", false, "Important: this fails."))
			for login, want := range map[string]int{agentNote: 1, "stranger": 0} {
				comments := printed(t, []map[string]any{{"body": body + "\n" + prartifact.Marker("review"), "user": map[string]string{"login": login}}})
				out, code, _ := judgeReview(t, agentNote, nil,
					response{Match: []string{pagePull + "/artifacts"}, Stderr: "gh: Not Found (HTTP 404)\n", Exit: 1},
					response{Match: []string{"issues/1/comments"}, Stdout: comments})
				sees(t, out, code, want, "pr-check #1")
			}
		}},
		{"an agent's page with no findings section, and a person's and another bot's page with an open finding", func(t *testing.T) {
			t.Parallel()
			out, code, _ := judgeReview(t, agentNote, []page{reviewStatus, {name: "review", by: agentNote, body: "Looks good.\n"}})
			sees(t, out, code, 1, "it has no findings section")
			body, _ := reviewPublished(t, reviewThread("r1", false, "Important: this fails."))
			for _, author := range []string{"dev", "other-bot"} {
				out, code, _ = judgeReview(t, author, []page{{name: "review", by: author, body: body}})
				sees(t, out, code, 0, "Passed.")
			}
		}},
		{"a page GitHub refuses for now, whose old comment only links to it", func(t *testing.T) {
			t.Parallel()
			refused := response{Match: []string{"/artifacts"}, Stderr: "gh: Not Found (HTTP 404)\n", Exit: 1}
			for login, n := range map[string]string{agentNote: "1", "author": "7"} {
				moved := printed(t, []map[string]any{{"body": prartifact.Moved + pagePR.URL() + "/artifacts/3\n\n" + prartifact.Marker("review"), "user": map[string]string{"login": login}}})
				saved := []response{refused, {Match: []string{"issues/" + n + "/comments"}, Stdout: moved}}
				if login == agentNote {
					out, code, _ := judgeReview(t, login, nil, saved...)
					sees(t, out, code, 0, "cannot read the review page")
					continue
				}
				rp := reviewGitHub(t, "", saved...)
				out, code := fitness(t, example(t, "happyRepo", nil), rp.env, "review", "publish", pagePR.URL())
				sees(t, out, code, 1, "fitness review")
				reviewWritesOnly(t, rp, "none")
			}
		}},
		{"a page GitHub fails to list, and one it cannot be reached for", func(t *testing.T) {
			t.Parallel()
			for answer, want := range map[string]int{"gh: Validation Failed (HTTP 422)\n": 1, "error connecting to api.github.com\n": 0} {
				out, code, _ := judgeReview(t, agentNote, nil, response{Match: []string{pagePull + "/artifacts"}, Stderr: answer, Exit: 1})
				sees(t, out, code, want, "cannot read the review page")
			}
		}},
		{"an agent's open finding on a PR opened before the check's release, and before any", func(t *testing.T) {
			t.Parallel()
			body, _ := reviewPublished(t, reviewThread("r1", false, "Important: this fails."))
			for _, released := range []response{reviewReleased("2027-01-03T00:00:00Z"), reviewReleased()} {
				out, code, rp := judgePage(t, agentNote, []page{reviewStatus, {name: "review", by: agentNote, body: body}}, released)
				sees(t, out, code, 0, "Passed.")
				if !rp.called("gh", "releases?", reviewEntry) {
					t.Errorf("want the release looked up, got gh calls %q", rp.calls("gh"))
				}
			}
			entry, err := os.ReadFile("../../changelog/2026-12-21-1846-review-artifact.md")
			mustDo(t, err)
			if !strings.HasPrefix(string(entry), reviewEntry+"\n") {
				t.Errorf("want this check's changelog entry under the heading it looks for, got %.40q", entry)
			}
		}},
		{"a page published while the PR's pr-check is red", func(t *testing.T) {
			t.Parallel()
			rp := reviewGitHub(t, "", response{Match: []string{"commits/" + pageHead + "/check-runs"}, Stdout: "failed\t501\tpr-check\n"},
				response{Match: []string{"check-runs/501/annotations"}, Stdout: "found\n"}, response{Match: []string{"-X POST", "actions/jobs/501/rerun"}})
			out, code := fitness(t, example(t, "happyRepo", nil), rp.env, "review", "publish", pagePR.URL(), "--commit="+reviewCommit)
			sees(t, out, code, 0, "fitness review: rerunning the failed pr-check (jobs: 1)")
		}},
	}.run(t)
}

// reviewEntry heads the changelog entry whose release starts the check.
const reviewEntry = "### 2026.12.21.1846"

// reviewReleased is GitHub listing the releases that carry the check, one
// published at each time.
func reviewReleased(times ...string) response {
	return response{Match: []string{"releases?", reviewEntry}, Stdout: strings.Join(times, "\n")}
}

// judgeReview is judgePage once the check is released.
func judgeReview(t *testing.T, author string, pages []page, saved ...response) (string, int, replays) {
	t.Helper()
	return judgePage(t, author, pages, append(saved, reviewReleased(pageReleased))...)
}

// reviewStatus is the status page an agent's PR needs beside its review page.
var reviewStatus = page{name: "status", commit: pageHead, by: agentNote}

// reviewCommit is a commit the review read, older than the PR's head.
const reviewCommit = "fedcba9876543210fedcba9876543210fedcba98"

// putReview is part of the call that publishes the review page.
const putReview = "-X PUT repos/" + repoPR + "/pulls/7/artifacts/review"

// reviewText is a summary that looks like a findings section.
const reviewText = "Two passes.\n\n## Findings\n\n- Open: none.\n"

// reviewLink is the link of the review comment named id.
func reviewLink(id string) string { return pagePR.URL() + "#discussion_" + id }

// reviewThreads are one finding of each kind, as gh prints them.
var reviewThreads = strings.Join([]string{
	reviewThread("r1", true, "Important: resolved alone."),
	strings.Replace(reviewThread("r2", false, `Nit: said to be fixed.\nMore.`, "author: Fixed: done."), `"line":4`, `"line":0`, 1),
	reviewThread("r3", false, "Nit: kept.", "author: Kept on purpose."),
	reviewThread("r4", true, "Nit: kept and resolved.", "author: Kept on purpose."),
	reviewThread("r5", false, "Important: nobody replied."),
	reviewThread("r6", false, "Important: only an app replied.", "app: Fixed: no."),
	reviewThread("r7", false, "Important: the reviewer asked again.", "author: Fixed: done.", "reviewer: Not yet."),
	reviewThread("r8", false, "a <!-- `b"+strings.Repeat("é", 130)),
	strings.Replace(reviewThread("r9", false, "Nit: an app's own PR.", "app: Fixed: done."), `"pullAuthor":"author"`, `"pullAuthor":"app"`, 1),
}, "\n")

// reviewThread is one thread as gh prints it: its finding, then replies,
// each "login: text".
func reviewThread(id string, resolved bool, finding string, replies ...string) string {
	opened := fmt.Sprintf(`{"url":"%s","body":"%s","author":"reviewer"}`, reviewLink(id), finding)
	latest := []string{opened}
	for i, reply := range replies {
		login, text, _ := strings.Cut(reply, ": ")
		latest = append(latest, fmt.Sprintf(`{"url":"%s-%d","body":"%s","author":"%s","bot":%t}`, reviewLink(id), i, text, login, login == "app"))
	}
	return fmt.Sprintf(`{"pullAuthor":"author","resolved":%t,"path":"a.go","line":4,"finding":%s,"latest":[%s]}`, resolved, opened, strings.Join(latest, ","))
}

// reviewGitHub is a stand-in GitHub that lists threads on pagePR and takes
// its review page, answering from saved first.
func reviewGitHub(t *testing.T, threads string, saved ...response) replays {
	t.Helper()
	saved = append(saved, response{Match: []string{"/check-runs?"}}, response{Match: []string{"title, body", "/pulls/7"}, Stdout: `{"author":"author"}`},
		response{Match: []string{putReview}, Stdout: `{"number":3}`}, response{Match: []string{"graphql", "reviewThreads"}, Stdout: threads}, pageLook)
	return standIn(t, map[string][]response{"gh": append(saved, pageNoComment...)})
}

// reviewPublished publishes pagePR's review page over threads, with a summary
// when args name a commit, and returns the page.
func reviewPublished(t *testing.T, threads string, args ...string) (string, replays) {
	t.Helper()
	rp := reviewGitHub(t, threads)
	repo := example(t, "happyRepo", map[string]string{"summary.md": reviewText})
	if len(args) > 0 {
		args = append(args, "--body-file=summary.md")
	}
	out, code := fitness(t, repo, rp.env, append([]string{"review", "publish", pagePR.URL()}, args...)...)
	sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
	return reviewSent(t, rp), rp
}

// reviewSent is the review page rp was sent.
func reviewSent(t *testing.T, rp replays) string {
	t.Helper()
	for _, call := range rp.calls("gh") {
		if _, sent, ok := strings.Cut(call, putReview+" "); ok {
			var page struct{ Body string }
			mustDo(t, json.Unmarshal([]byte(sent), &page))
			return page.Body
		}
	}
	t.Fatalf("no review page was published: %q", rp.calls("gh"))
	return ""
}

// reviewWritesOnly asserts GitHub got no write but the one want names.
func reviewWritesOnly(t *testing.T, rp replays, want string) {
	t.Helper()
	writes := slices.DeleteFunc(rp.calls("gh"), func(c string) bool {
		return strings.Contains(c, want) || !strings.Contains(c, "-X ") && !strings.Contains(c, "mutation")
	})
	if len(writes) > 0 {
		t.Errorf("want no other write, got %q", writes)
	}
}

// reviewListed is GitHub holding page as author's review page on pagePR.
func reviewListed(t *testing.T, page string) []response {
	t.Helper()
	one := map[string]any{"number": 3, "name": "review", "creator": map[string]string{"login": "author"}, "body": page}
	return []response{
		{Match: []string{"pulls/7/artifacts?"}, Stdout: printed(t, []any{one})},
		{Match: []string{"pulls/7/artifacts/3?"}, Stdout: printed(t, one)},
	}
}
