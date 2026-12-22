package requirements

import (
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// Test0178_1 calls the shared package in this process, whose PATH holds the
// stand-in gh, so its cases never run side by side.
func Test0178_1(t *testing.T) {
	cases{
		{"a page tied to no commit yet, and one with an empty body", func(t *testing.T) {
			rp := pageGitHub(t, response{Match: []string{putPage}, Stdout: `{"number":3,"commit_oid":"` + pageHead + `","updated_at":null}`})
			a, err := prartifact.Publish(t.Context(), pagePR, prartifact.Document{Name: "review", Body: "Hi"})
			if err != nil || a.URL != pagePR.URL()+"/artifacts/3" || !rp.called("gh", putPage, `{"body":"Hi","commit_oid":"`+pageHead+`","type":"generic"}`) {
				t.Errorf("Publish = %+v, %v after %q", a, err, rp.calls("gh"))
			}
			if _, err := prartifact.Publish(t.Context(), pagePR, prartifact.Document{Name: "review", Body: " \n"}); err == nil {
				t.Error("an empty body published")
			}
		}},
		{"a page with an image and a video, published by an Actions job", func(t *testing.T) {
			dir := pageFiles(t)
			rp := pageGitHub(t,
				response{Match: []string{"attachment-uploads"}, Stdout: `{"upload_token":"grant"}`},
				response{Match: []string{"name=home.png", "repository_id=5&upload_token=grant"}, Stdout: `{"url":"https://example.com/1"}`},
				response{Match: []string{"name=tap.mov", "repository_id=5&upload_token=grant"}, Stdout: `{"url":"https://example.com/2"}`},
				response{Match: []string{putPage}, Stdout: `{"number":3}`})
			t.Setenv("GITHUB_ACTIONS", "true")
			_, err := prartifact.Publish(t.Context(), pagePR, prartifact.Document{Name: "review", Body: "Hi\n", Attachments: []prartifact.Attachment{
				{Path: filepath.Join(dir, "home.png"), Caption: "Home [dark]"}, {Path: filepath.Join(dir, "tap.mov")},
			}})
			want := `"Hi\n\nHome [dark]\n\n![Home \\[dark\\]](https://example.com/1)\n\ntap.mov\n\nhttps://example.com/2\n"`
			if err != nil || !rp.called("gh", putPage, want) {
				t.Errorf("want the page to hold %s, got %v after %q", want, err, rp.calls("gh"))
			}
		}},
		{"a real PR named by FITNESS_LIVE_PR, and a page with an image", func(t *testing.T) {
			pr, dot := realPR(t), filepath.Join(t.TempDir(), "dot.png")
			f, err := os.Create(dot)
			mustDo(t, err)
			mustDo(t, errors.Join(png.Encode(f, image.NewGray(image.Rect(0, 0, 8, 8))), f.Close()))
			_, err = prartifact.Publish(t.Context(), pr, prartifact.Document{Name: "live-test", Body: "One dot.", Attachments: []prartifact.Attachment{{Path: dot}}})
			mustDo(t, err)
			a, _, err := prartifact.Read(t.Context(), pr, "live-test", "")
			if err != nil || !strings.Contains(a.Body, "![dot.png](https://github.com/user-attachments/assets/") {
				t.Errorf("the page holds no image: %+v, %v", a, err)
			}
		}},
		{"a page with files GitHub refuses", func(t *testing.T) {
			dir, rp := pageFiles(t), pageGitHub(t)
			var files []prartifact.Attachment
			refused := []string{"notes.txt", "empty.png", "big.png", "gone.png"}
			for _, name := range append([]string{"home.png"}, refused...) {
				files = append(files, prartifact.Attachment{Path: filepath.Join(dir, name)})
			}
			_, err := prartifact.Publish(t.Context(), pagePR, prartifact.Document{Name: "review", Body: "Hi", Attachments: files})
			pageRefused(t, err, refused...)
			if calls := rp.calls("gh"); len(calls) > 0 {
				t.Errorf("want no call before every file passes, got %q", calls)
			}
		}},
		{"a repo without artifacts, with no comment, the tool's own, and a stranger's with the marker", func(t *testing.T) {
			for comments, want := range map[string]string{
				"[]": "link1", "[" + pageComment + "]": "link9", "[" + strings.Replace(pageComment, "app[bot]", "stranger", 1) + "]": "link1",
			} {
				link, err := pageWithout(t, "gh: Not Found (HTTP 404)", comments)
				if err != nil || link != want {
					t.Errorf("with comments %s: got %q, %v; want %q", comments, link, err, want)
				}
			}
		}},
		{"a repo that got artifacts after a comment stood in, and the publish after that", func(t *testing.T) {
			moved := "This page is now at " + pagePR.URL() + "/artifacts/3"
			for comment, edits := range map[string]int{pageComment: 1, strings.Replace(pageComment, "Old", moved, 1): 0} {
				rp := pageGitHub(t, response{Match: []string{putPage}, Stdout: `{"number":3}`}, response{Match: []string{"--paginate"}, Stdout: "[" + comment + "]"},
					response{Match: []string{"-X PATCH", "issues/comments/9"}, Stdout: `{}`})
				link, err := prartifact.PublishOrComment(t.Context(), pagePR, prartifact.Document{Name: "review", Body: "Hi"})
				if err != nil || link != pagePR.URL()+"/artifacts/3" || rp.count("gh", "-X PATCH", moved) != edits {
					t.Errorf("got %q, %v, want %d edits pointing at the page, after %q", link, err, edits, rp.calls("gh"))
				}
			}
		}},
		{"a page too long for a comment", func(t *testing.T) {
			rp := pageGitHub(t, response{Match: []string{putPage}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1}, response{Match: []string{"-X POST"}, Stdout: `{"html_url":"link1"}`})
			_, err := prartifact.PublishOrComment(t.Context(), pagePR, prartifact.Document{Name: "review", Body: strings.Repeat("é", 70_000)})
			if err != nil || !rp.called("gh", "-X POST", `The rest does not fit in a comment.\n\n`) || rp.called("gh", "-X POST", strings.Repeat("é", 65_500)) {
				t.Errorf("want the comment cut and saying so, got %v", err)
			}
		}},
		{"a page whose image the token may not upload", func(t *testing.T) {
			rp := pageGitHub(t, response{Match: []string{"name=home.png"}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1})
			link, err := prartifact.PublishOrComment(t.Context(), pagePR, prartifact.Document{Name: "review", Body: "Hi", Attachments: []prartifact.Attachment{{Path: filepath.Join(pageFiles(t), "home.png")}}})
			pageRefused(t, err, "home.png", "write the repo's contents", "HTTP 404")
			if errors.Is(err, prartifact.ErrUnavailable) || rp.called("gh", "/comments") || rp.called("gh", putPage) {
				t.Errorf("want nothing published, got %q, %v after %q", link, err, rp.calls("gh"))
			}
		}},
		{"a page GitHub finds invalid, and one it rate limits", func(t *testing.T) {
			for _, answer := range []string{"gh: Validation Failed (HTTP 422)", "gh: You have exceeded a secondary rate limit (HTTP 403)"} {
				link, err := pageWithout(t, answer, "[]")
				pageRefused(t, err, answer)
				if link != "" || errors.Is(err, prartifact.ErrUnavailable) {
					t.Errorf("after %s: got %q, %v", answer, link, err)
				}
			}
		}},
	}.runAlone(t)
}

func Test0178_2(t *testing.T) {
	cases{
		{"a PR with one name published by two accounts for an older commit, listed over two pages", func(t *testing.T) {
			rp := pageGitHub(t,
				response{Match: []string{"artifacts?per_page=100&commit_oid=all --jq"}, Stdout: `[{"number":1,"name":"review","updated_at":"2026-01-02T00:00:00Z","creator":{"login":"app[bot]"}},{"number":2,"name":"other","updated_at":"2026-01-03T00:00:00Z"}]` +
					`[{"number":4,"name":"review","updated_at":"2026-01-01T00:00:00Z","creator":{"login":"dev"}}]`},
				response{Match: []string{"artifacts/1?per_page=1 --jq .artifact"}, Stdout: `{"number":1,"body":"app's","commit_oid":"old"}`},
				response{Match: []string{"artifacts/4?per_page=1 --jq .artifact"}, Stdout: `{"number":4,"body":"dev's","commit_oid":"old"}`})
			for author, want := range map[string]string{"": "app's", "app": "app's", "app[bot]": "app's", "dev[bot]": "", "dev": "dev's", "stranger": ""} {
				pageReads(t, author, want)
			}
			if rp.called("gh", "commit_oid=all --jq", "body") {
				t.Errorf("a list must leave out the bodies, got %q", rp.calls("gh"))
			}
		}},
		{"a PR with no page of that name", func(t *testing.T) {
			pageGitHub(t, response{Match: []string{"commit_oid=all"}, Stdout: `[{"number":2,"name":"other","updated_at":null}]`})
			if _, found, err := prartifact.Read(t.Context(), pagePR, "gone", ""); found || err != nil {
				t.Errorf("a name nobody published: found %v, %v", found, err)
			}
		}},
	}.runAlone(t)
}

func Test0178_3(t *testing.T) {
	cases{
		{"PRs in each state, each written twice", func(t *testing.T) {
			t.Parallel()
			for name, c := range map[string]struct{ state, want string }{
				"a draft":                {`"isDraft":true,"reviewDecision":"REVIEW_REQUIRED"`, "Draft|the author, who has it in draft"},
				"one ready for review":   {`"reviewDecision":"REVIEW_REQUIRED"`, "Ready for review|your approval"},
				"one to change":          {`"reviewDecision":"CHANGES_REQUESTED"`, "Ready for review|the requested changes"},
				"an approved one":        {`"reviewDecision":"APPROVED"`, "Approved|nothing"},
				"one needing no review":  {`"reviewDecision":""`, "Ready for review|nothing"},
				"one with conflicts too": {`"reviewDecision":"REVIEW_REQUIRED","mergeable":"CONFLICTING"`, "Ready for review|a fix for the conflicts; your approval"},
			} {
				head, waits, _ := strings.Cut(c.want, "|")
				run := writesStatus(t, pushed, viewPR(c.state, passedStack))
				want := head + " · commit [`0123456`](https://github.com/" + repoPR + "/commit/" + pageHead + ")  \nChecks: 1 passed, 0 failed  \nReview threads: none  \nConflicts: "
				hasAll(t, name, run.out, want, "  \nWaiting on: "+waits+"  \nUpdated at the last push, review or check.\n")
				if again := writesStatus(t, pushed, viewPR(c.state, passedStack)); again.out != run.out {
					t.Errorf("%s reads %q, then %q", name, run.out, again.out)
				}
			}
		}},
		{"a merged PR, a closed one, and one in a stack with an open thread", func(t *testing.T) {
			t.Parallel()
			for state, want := range map[string]string{"MERGED": "Merged · commit", "CLOSED": "Closed · commit"} {
				run := writesStatus(t, pushed, viewPR(`"state":"`+state+`","reviewDecision":"APPROVED"`, passedStack))
				hasAll(t, state, run.out, want, "Updated at")
				absentText(t, run.out, "Waiting on")
			}
			stacked := `[[{"number":9,"open":true,"pull_requests":[{"number":7,"state":"open"},{"number":8,"state":"open"}]}]]`
			run := writesStatus(t, pushed, viewPR(`"reviewDecision":"APPROVED"`, passedStack),
				response{Match: []string{"reviewThreads"}, Stdout: "true\nfalse\n"},
				response{Match: []string{"--slurp repos/" + repoPR + "/stacks"}, Stdout: stacked},
				response{Match: []string{"/stacks/9"}, Stdout: `{"pull_requests":[{"number":7,"state":"open","head":{"ref":"a"}},{"number":8,"state":"open","head":{"ref":"b"},"base":{"ref":"a"}}]}`})
			hasAll(t, "a stacked PR", run.out, "Review threads: 1 of 2 resolved", "Waiting on: the open review threads; the rest of its stack, [#8](https://github.com/"+repoPR+"/pull/8)")
		}},
		{"checks that failed, passed after a cancelled run, were skipped, still run or are the router's own", func(t *testing.T) {
			t.Parallel()
			run := writesStatus(t, pushed, viewPR(`"reviewDecision":""`,
				statusCheck("CI", "zebra", "FAILURE"), statusCheck("CI", "a`b](https://bad.example) @dev", "FAILURE"),
				statusCheck("CI", "speed", "CANCELLED"), strings.Replace(statusCheck("CI", "speed", "SUCCESS"), "10:00", "10:05", 1),
				statusCheck("CI", "swift", "SKIPPED"), statusCheck("CI", "lint", ""),
				statusCheck("Fitness router", "router / pr-status", "CANCELLED"), statusCheck("Fitness router", "router / auto-merge", "FAILURE"),
				statusCheck("Fitness router", "router / org-fitness / fitness", "SUCCESS")))
			link := "](https://github.com/" + repoPR + "/actions/runs/1/job/2)"
			hasAll(t, "the checks", run.out,
				"Checks: 2 passed, 2 failed, 1 running: [`CI / a'b](https://bad.example) @dev`"+link+", [`CI / zebra`"+link,
				"Waiting on: the failed checks; the running checks")
			run = writesStatus(t, pushed, viewPR(`"reviewDecision":""`))
			hasAll(t, "no checks", run.out, "Checks: none yet", "Waiting on: the checks to start")
		}},
		{"a PR whose conflicts, threads and stack GitHub does not answer", func(t *testing.T) {
			t.Parallel()
			run := writesStatus(t, pushed, viewPR(`"reviewDecision":"APPROVED","mergeable":"UNKNOWN"`, passedStack),
				response{Match: []string{"reviewThreads"}, Stderr: "gh: HTTP 502", Exit: 1},
				response{Match: []string{"/stacks"}, Stderr: "gh: HTTP 502", Exit: 1})
			hasAll(t, "the status", run.out, "Review threads: unknown", "Conflicts: unknown", "Waiting on: unknown")
			if got := run.rp.count("gh", "pr view 7"); got != 6 {
				t.Errorf("want GitHub asked six times whether the PR conflicts, got %d", got)
			}
		}},
	}.run(t)
}

func Test0178_4(t *testing.T) {
	cases{
		{"a push to a PR with no status, then to one with a status and a stranger's copy", func(t *testing.T) {
			t.Parallel()
			run := writesStatus(t, pushed, viewPR(`"reviewDecision":""`, passedStack))
			for _, call := range []string{putStatus, "-X POST repos/" + repoPR + "/issues/7/comments"} {
				if run.rp.count("gh", call, `"body":"Ready for review · commit [`, `Conflicts: none  \nWaiting on: nothing  \nUpdated at`) != 1 {
					t.Errorf("want one %s with the status, got %q", call, run.rp.calls("gh"))
				}
			}
			mine := strings.Replace(strings.Replace(pageComment, "review", "status", 1), `"id":9`, `"id":8`, 1)
			theirs := strings.Replace(strings.Replace(pageComment, "review", "status", 1), "app[bot]", "stranger", 1)
			run = writesStatus(t, pushed, viewPR(`"reviewDecision":""`, passedStack),
				response{Match: []string{"--paginate", "/issues/7/comments"}, Stdout: "[" + theirs + "," + mine + "]"},
				response{Match: []string{"-X PATCH", "issues/comments/8"}, Stdout: `{"html_url":"link8"}`})
			if run.rp.count("gh", "-X PATCH", "Ready for review") != 1 || run.rp.called("gh", "-X POST") {
				t.Errorf("want its own comment edited and none added, got %q", run.rp.calls("gh"))
			}
		}},
		{"a push GitHub shows late, one it never shows, and one a newer push follows", func(t *testing.T) {
			t.Parallel()
			old, newer := strings.Repeat("a", 40), strings.Repeat("b", 40)
			at := func(head string) response { return viewPR(`"reviewDecision":"","headRefOid":"`+head+`"`, passedStack) }
			push := statusEventOf{"pull_request", map[string]any{"action": "synchronize", "before": old, "after": pageHead,
				"pull_request": map[string]any{"number": 7, "head": map[string]any{"sha": pageHead}}}}
			late := at(old)
			late.Times = 2
			if run := writesStatus(t, push, late, at(pageHead)); !run.rp.called("gh", putStatus, `"commit_oid":"`+pageHead) {
				t.Errorf("want the status at the pushed commit, got %q", run.rp.calls("gh"))
			}
			run := writesStatus(t, push, at(old))
			hasAll(t, "a head that never comes", run.out, "::warning::The PR status is not up to date: GitHub still shows #7 at aaaaaaa, the commit before this push")
			if run.rp.called("gh", "-X ") {
				t.Errorf("want nothing written, got %q", run.rp.calls("gh"))
			}
			run = writesStatus(t, push, at(newer))
			if !run.rp.called("gh", putStatus, "/commit/"+newer, `"commit_oid":"`+newer) {
				t.Errorf("want the newer push's status, got %q", run.rp.calls("gh"))
			}
		}},
		{"a workflow run that ended on a fork's PR, on an older commit, on two PRs, and with no repo", func(t *testing.T) {
			t.Parallel()
			ours := `{"number":7,"head":{"sha":"` + pageHead + `","repo":{"full_name":"dev/example"}}}`
			pulls := func(list string) response {
				return response{Match: []string{"pulls?state=open&per_page=100&head=" + url.QueryEscape("dev:fix/tabs")}, Stdout: "[" + list + "]"}
			}
			view := viewPR(`"reviewDecision":""`, passedStack)
			run := writesStatus(t, ended("dev/example"), view, pulls(ours))
			hasAll(t, "a fork's PR", run.out, "Ready for review · commit")
			for name, list := range map[string]string{
				"no PR":           "",
				"an older commit": strings.Replace(ours, pageHead, "old", 1),
				"another repo":    strings.Replace(ours, "dev/example", "dev/other", 1),
				"two PRs":         ours + "," + ours,
			} {
				run := writesStatus(t, ended("dev/example"), view, pulls(list))
				hasAll(t, name, run.out, "belongs to no single open pull request")
				if run.rp.called("gh", "-X ") {
					t.Errorf("%s: want nothing written, got %q", name, run.rp.calls("gh"))
				}
			}
			run = writesStatus(t, ended(""), view)
			hasAll(t, "a deleted fork", run.out, "belongs to no single open pull request")
		}},
		{"a PR GitHub will not show, then a page and a comment it refuses", func(t *testing.T) {
			t.Parallel()
			view := viewPR(`"reviewDecision":""`, passedStack)
			for name, refused := range map[string][]string{"view": {"pr view 7"}, "page": {putStatus}, "comment": {"-X POST", "/comments"}} {
				run := writesStatus(t, pushed, response{Match: refused, Stderr: "gh: Validation Failed (HTTP 422)", Exit: 1}, view)
				hasAll(t, name, run.out, "::warning::The PR status is not up to date: ")
			}
		}},
	}.run(t)
}

// statusEventOf is an event that writes the status of pagePR.
type statusEventOf struct {
	name    string
	payload map[string]any
}

// pushed is a push to pagePR.
var pushed = statusEventOf{"pull_request", map[string]any{"action": "synchronize", "pull_request": map[string]any{"number": 7}}}

// ended is the end of a workflow run at pageHead on repo's branch fix/tabs.
// It lists no PR, as a fork's never does.
func ended(repo string) statusEventOf {
	run := map[string]any{"head_branch": "fix/tabs", "head_sha": pageHead, "pull_requests": []any{}}
	if repo != "" {
		run["head_repository"] = map[string]any{"full_name": repo, "owner": map[string]any{"login": "dev"}}
	}
	return statusEventOf{"workflow_run", map[string]any{"action": "completed", "workflow_run": run}}
}

// viewPR is GitHub showing pagePR, open and free of conflicts unless state
// says otherwise, with the check runs checks.
func viewPR(state string, checks ...string) response {
	view := map[string]any{"state": "OPEN", "mergeable": "MERGEABLE", "headRefOid": pageHead, "baseRefName": "main"}
	_ = json.Unmarshal([]byte("{"+state+"}"), &view)
	view["statusCheckRollup"] = json.RawMessage("[" + strings.Join(checks, ",") + "]")
	raw, _ := json.Marshal(view)
	return response{Match: []string{"pr view 7 --repo " + repoPR}, Stdout: string(raw)}
}

// statusCheck is a check run of workflow that ended in conclusion, or still
// runs when that is empty.
func statusCheck(workflow, name, conclusion string) string {
	status := "COMPLETED"
	if conclusion == "" {
		status = "IN_PROGRESS"
	}
	raw, _ := json.Marshal(map[string]string{"workflowName": workflow, "name": name, "status": status, "conclusion": conclusion,
		"startedAt": "2026-12-13T10:00:00Z", "detailsUrl": "https://github.com/" + repoPR + "/actions/runs/1/job/2"})
	return string(raw)
}

// writesStatus runs the status step on event, GitHub answering from first
// before all else. The step passes whatever GitHub answers.
func writesStatus(t *testing.T, event statusEventOf, first ...response) ciRun {
	t.Helper()
	saved := append(first,
		response{Match: []string{"reviewThreads"}},
		response{Match: []string{"--slurp repos/" + repoPR + "/stacks"}, Stdout: "[[]]"},
		response{Match: []string{putStatus}, Stdout: `{"number":3}`}, takesComment, pageLook)
	run := runFitnessCI(t, ciStep{file: "pr-status", command: "pr-status", saved: map[string][]response{"gh": append(saved, pageNoComment...)},
		env: append(actionsEvent(t, event.name, event.payload), "GITHUB_WORKFLOW=Fitness router", "FITNESS_MERGEABLE_WAIT=1ms")})
	if run.code != 0 {
		t.Errorf("the status step failed with exit %d:\n%s", run.code, run.out)
	}
	return run
}

// pageReads asserts author's review page holds want, or is missing for "".
func pageReads(t *testing.T, author, want string) {
	t.Helper()
	a, found, err := prartifact.Read(t.Context(), pagePR, "review", author)
	if err != nil || a.Body != want || found != (want != "") {
		t.Errorf("Read by %q = %+v, %v, %v; want body %q", author, a, found, err, want)
	}
}

// realPR is the real PR FITNESS_LIVE_PR links, which its cases publish on:
//
//	FITNESS_LIVE_PR=<link> sh tests/requirements.sh -run 'Test0178' -v
func realPR(t *testing.T) prartifact.PR {
	t.Helper()
	link := os.Getenv("FITNESS_LIVE_PR")
	if link == "" {
		t.Skip("set FITNESS_LIVE_PR to a PR's link to publish on it")
	}
	pr, err := prartifact.ParsePR(link, "")
	mustDo(t, err)
	return pr
}

// putStatus is part of the call that publishes the status page.
const putStatus = "-X PUT repos/" + repoPR + "/pulls/7/artifacts/status"

// takesComment is GitHub taking a new comment on pagePR.
var takesComment = response{Match: []string{"-X POST repos/" + repoPR + "/issues/7/comments"}, Stdout: `{"html_url":"link1"}`}

// pageRefused asserts err names each of wants.
func pageRefused(t *testing.T, err error, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error naming %s, got %v", want, err)
		}
	}
}

// pageComment is the app's comment standing in for the review page.
const pageComment = `{"id":9,"body":"Old\n\n<!-- fitness-artifact:review -->","html_url":"link9","user":{"login":"app[bot]"}}`

// pagePR is the PR the pages are published on, and pageHead its head commit.
var pagePR = prartifact.PR{Repo: repoPR, Number: 7}

const pageHead = "0123456789012345678901234567890123456789"

// putPage is part of the call that publishes the review page.
const putPage = "-X PUT repos/" + repoPR + "/pulls/7/artifacts/review"

// pageLook is GitHub's answer to a read of the draft pagePR.
var pageLook = response{
	Match:  []string{"api repos/" + repoPR + "/pulls/7"},
	Stdout: `{"draft":true,"head":{"sha":"` + pageHead + `"},"base":{"repo":{"id":5}}}`,
}

// pageNoComment is GitHub naming the signed-in app and listing no comment on
// pagePR.
var pageNoComment = []response{
	{Match: []string{"graphql"}, Stdout: `{"data":{"viewer":{"login":"app"}}}`},
	{Match: []string{"--paginate repos/" + repoPR + "/issues/7/comments"}, Stdout: "[]"},
}

// pageGitHub puts a stand-in gh on this process's PATH that answers from
// saved and with pagePR.
func pageGitHub(t *testing.T, saved ...response) replays {
	t.Helper()
	rp := standIn(t, map[string][]response{"gh": append(append(saved, pageLook), pageNoComment...)})
	t.Setenv("GITHUB_ACTIONS", "")
	for _, kv := range rp.env {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
	}
	return rp
}

// pageWithout publishes the review page or its comment, where GitHub refuses
// the artifact with answer and lists comments.
func pageWithout(t *testing.T, answer, comments string) (string, error) {
	t.Helper()
	pageGitHub(t,
		response{Match: []string{putPage}, Stderr: answer, Exit: 1},
		response{Match: []string{"--paginate repos/" + repoPR + "/issues/7/comments"}, Stdout: comments},
		response{Match: []string{"-X POST repos/" + repoPR + "/issues/7/comments"}, Stdout: `{"html_url":"link1"}`},
		response{Match: []string{"-X PATCH repos/" + repoPR + "/issues/comments/9"}, Stdout: `{"html_url":"link9"}`})
	return prartifact.PublishOrComment(t.Context(), pagePR, prartifact.Document{Name: "review", Body: "Hi"})
}

// pageFiles writes two files GitHub takes and three it refuses, and returns
// their folder.
func pageFiles(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, map[string]string{"home.png": "x", "tap.mov": "x", "notes.txt": "x", "big.png": "x"})
	mustDo(t, os.WriteFile(filepath.Join(dir, "empty.png"), nil, 0o644))
	mustDo(t, os.Truncate(filepath.Join(dir, "big.png"), prartifact.MaxImageBytes+1))
	return dir
}
