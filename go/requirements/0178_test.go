package requirements

import (
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
		{"a draft PR, then the same PR said to be ready by another agent", func(t *testing.T) {
			t.Parallel()
			rp := statusGitHub(t)
			out, code := statusPublish(t, rp, "Claimed.\n", "CLAUDECODE=1")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			out, code = statusPublish(t, rp, "Done.\n", "--state=ready", "--agent=Codex")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			puts := slices.DeleteFunc(rp.calls("gh"), func(c string) bool { return !strings.Contains(c, putStatus) })
			if len(puts) != 2 {
				t.Fatalf("want the status page published twice, got %q", puts)
			}
			for i, row := range []string{`Claude \| building \| .* \|\\n\\nClaimed\.`, `Codex \| ready \| .* \|\\n\\nDone\.`} {
				opening := `"body":"\| Head commit \| Agent \| State \| Updated \|.*/commit/` + pageHead + `\) \| `
				if !regexp.MustCompile(opening + row).MatchString(puts[i]) {
					t.Errorf("publish %d must open with %s, got %s", i+1, row, puts[i])
				}
			}
		}},
		{"a command line with no PR, no file, no agent, an empty file or an unknown state", func(t *testing.T) {
			t.Parallel()
			rp, repo := statusGitHub(t), example(t, "happyRepo", map[string]string{"note.md": "Hi\n", "blank.md": "\n"})
			for want, args := range map[string][]string{
				"say what to do: publish":  {},
				"name one PR":              {"publish", "--body-file=note.md", "--agent=Codex"},
				`"abc" is no pull request`: {"publish", "abc", "--body-file=note.md", "--agent=Codex"},
				"--body-file":              {"publish", pagePR.URL(), "--agent=Codex"},
				"--agent":                  {"publish", pagePR.URL(), "--body-file=note.md"},
				"blank.md is empty":        {"publish", pagePR.URL(), "--body-file=blank.md", "--agent=Codex"},
				`not "done"`:               {"publish", pagePR.URL(), "--body-file=note.md", "--agent=Codex", "--state=done"},
			} {
				out, code := fitness(t, repo, append(rp.env, "CLAUDECODE="), append([]string{"status"}, args...)...)
				if code == 0 || !strings.Contains(out, want) {
					t.Errorf("status %q: exit %d, want %q in:\n%s", args, code, want, out)
				}
			}
			if calls := rp.calls("gh"); len(calls) > 0 {
				t.Errorf("want no GitHub call, got %q", calls)
			}
		}},
		{"a real PR named by FITNESS_LIVE_PR, published on twice", func(t *testing.T) {
			t.Parallel()
			pr, repo := realPR(t), example(t, "happyRepo", map[string]string{"first.md": "First text.\n", "second.md": "Second text.\n"})
			for _, file := range []string{"first.md", "second.md"} {
				out, code := fitness(t, repo, nil, "status", "publish", pr.URL(), "--body-file", file, "--agent=Claude")
				sees(t, out, code, 0, pr.TabURL())
			}
			all, err := prartifact.List(t.Context(), pr)
			mustDo(t, err)
			all = slices.DeleteFunc(all, func(a prartifact.Artifact) bool { return a.Name != "status" })
			page, _, err := prartifact.Read(t.Context(), pr, "status", "")
			mustDo(t, err)
			if len(all) != 1 || !strings.HasSuffix(strings.TrimSpace(page.Body), "Second text.") {
				t.Errorf("want one status page holding the second text, got %+v and %+v", all, page)
			}
		}},
	}.run(t)
}

func Test0178_4(t *testing.T) {
	cases{
		{"a PR with no comment yet, then one with the status comment and a stranger's copy", func(t *testing.T) {
			t.Parallel()
			rp := statusGitHub(t)
			out, code := statusPublish(t, rp, "Claimed.\n", "--agent=Claude")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			want := []string{"-X POST", `{"body":"Status by Claude: building at commit [`, "/commit/" + pageHead, "The same text is on this PR's Artifacts tab, as its [status page](" + pagePR.URL() + `/artifacts/3).\n\n## Status\n\nClaimed.`, "fitness-artifact:status --"}
			if !rp.called("gh", want...) || rp.called("gh", "/comments", "| --- |") {
				t.Errorf("want one comment holding %q and no table, got %q", want, rp.calls("gh"))
			}
			mine := strings.Replace(strings.Replace(pageComment, "review", "status", 1), `"id":9`, `"id":8`, 1)
			theirs := strings.Replace(strings.Replace(pageComment, "review", "status", 1), "app[bot]", "stranger", 1)
			rp = statusHalf(t, response{Match: []string{"--paginate", "/issues/7/comments"}, Stdout: "[" + theirs + "," + mine + "]"},
				response{Match: []string{"-X PATCH", "issues/comments/8"}, Stdout: `{"html_url":"link8"}`})
			out, code = statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			if rp.count("gh", "-X PATCH", "Done.") != 1 || rp.called("gh", "-X POST") {
				t.Errorf("want its own comment edited and none added, got %q", rp.calls("gh"))
			}
		}},
		{"a page published whose comment GitHub refuses, then the reverse", func(t *testing.T) {
			t.Parallel()
			rp := statusHalf(t, response{Match: []string{"-X POST", "/comments"}, Stderr: "gh: Validation Failed (HTTP 422)", Exit: 1})
			out, code := statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 1, "the page is published at "+pagePR.URL()+"/artifacts/3, but its comment is not written")
			rp = statusHalf(t, response{Match: []string{putStatus}, Stderr: "gh: Validation Failed (HTTP 422)", Exit: 1})
			out, code = statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 1, "the comment is written at link1, but the page is not published")
		}},
		{"a repo that refuses artifacts", func(t *testing.T) {
			t.Parallel()
			rp := statusHalf(t, response{Match: []string{putStatus}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1})
			out, code := statusPublish(t, rp, "Done.\n", "--agent=Claude")
			sees(t, out, code, 0, "link1")
			if rp.called("gh", "-X POST", "Artifacts tab") {
				t.Errorf("want no word of a page that is not there, got %q", rp.calls("gh"))
			}
		}},
		{"a text with a table, then one that shows a table as code", func(t *testing.T) {
			t.Parallel()
			table := "| Test | Result |\n| --- | --- |\n| Parser | passes |\n"
			rp := statusGitHub(t)
			for _, text := range []string{table, strings.ReplaceAll(table, "\n", "\r\n"), "> " + strings.ReplaceAll(table, "\n|", "\n> |")} {
				out, code := statusPublish(t, rp, text, "--agent=Claude")
				sees(t, out, code, 1, "note.md holds a table, which a phone cuts off; write a list")
			}
			if calls := rp.calls("gh"); len(calls) > 0 {
				t.Errorf("want no GitHub call, got %q", calls)
			}
			out, code := statusPublish(t, rp, "```\n"+table+"```\n", "--agent=Claude")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
		}},
		{"the comment that a publish writes, judged by the comment checks", func(t *testing.T) {
			t.Parallel()
			rp := statusGitHub(t)
			_, _ = statusPublish(t, rp, "The parser reads tabs, and its test passes.\n\nWhat remains:\n\n- The docs come next.\n- CI runs on this commit.\n\nNothing blocks it.\n", "--agent=Claude")
			body := regexp.MustCompile(`\{"body":("Status by .*?")\}`).FindStringSubmatch(strings.Join(rp.calls("gh"), "\n"))
			if body == nil {
				t.Fatalf("no comment written, got %q", rp.calls("gh"))
			}
			var text string
			mustDo(t, json.Unmarshal([]byte(body[1]), &text))
			out, code := fitness(t, example(t, "happyRepo", nil), rp.env, "comment-check", "--blob", text)
			sees(t, out, code, 0, "checks passed")
		}},
	}.run(t)
}

// statusHalf is statusGitHub answering from first before all else.
func statusHalf(t *testing.T, first ...response) replays {
	t.Helper()
	return standIn(t, map[string][]response{"gh": append(append(first, response{Match: []string{putStatus}, Stdout: `{"number":3}`}, takesComment, pageLook), pageNoComment...)})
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

// statusGitHub is a stand-in GitHub that takes pagePR's status page.
func statusGitHub(t *testing.T) replays {
	t.Helper()
	return statusHalf(t)
}

// takesComment is GitHub taking a new comment on pagePR.
var takesComment = response{Match: []string{"-X POST repos/" + repoPR + "/issues/7/comments"}, Stdout: `{"html_url":"link1"}`}

// statusPublish publishes body as pagePR's status page with extra, each an
// argument or a KEY=value for the environment.
func statusPublish(t *testing.T, rp replays, body string, extra ...string) (string, int) {
	t.Helper()
	repo := example(t, "happyRepo", map[string]string{"note.md": body})
	env, args := append(rp.env, "CLAUDECODE="), []string{"status", "publish", "--body-file", "note.md", pagePR.URL()}
	for _, e := range extra {
		if strings.HasPrefix(e, "--") {
			args = append(args, e)
		} else {
			env = append(env, e)
		}
	}
	return fitness(t, repo, env, args...)
}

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
