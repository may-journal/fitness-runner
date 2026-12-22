package requirements

import (
	"errors"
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
			own := `{"id":9,"body":"Old\n\n<!-- fitness:artifact:review -->","html_url":"link9","user":{"login":"app[bot]"}}`
			for comments, want := range map[string]string{
				"[]": "link1", "[" + own + "]": "link9", "[" + strings.Replace(own, "app[bot]", "stranger", 1) + "]": "link1",
			} {
				link, err := pageWithout(t, "gh: Not Found (HTTP 404)", comments)
				if err != nil || link != want {
					t.Errorf("with comments %s: got %q, %v; want %q", comments, link, err, want)
				}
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
		{"a PR with one name published by two accounts, listed over two pages", func(t *testing.T) {
			pageGitHub(t, response{Match: []string{"artifacts?per_page=100&commit_oid=all"}, Stdout: `[{"number":1,"name":"review","updated_at":"2026-01-02T00:00:00Z"},{"number":2,"name":"other","updated_at":"2026-01-03T00:00:00Z"}]` +
				`[{"number":4,"name":"review","updated_at":"2026-01-01T00:00:00Z"}]`})
			a, found, err := prartifact.Read(t.Context(), pagePR, "review")
			if err != nil || !found || a.URL != pagePR.URL()+"/artifacts/1" {
				t.Errorf("Read = %+v, %v, %v", a, found, err)
			}
		}},
		{"a PR with no page of that name", func(t *testing.T) {
			pageGitHub(t, response{Match: []string{"commit_oid=all"}, Stdout: `[{"number":2,"name":"other","updated_at":null}]`})
			if _, found, err := prartifact.Read(t.Context(), pagePR, "gone"); found || err != nil {
				t.Errorf("a name nobody published: found %v, %v", found, err)
			}
		}},
	}.runAlone(t)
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

// pageGitHub puts a stand-in gh on this process's PATH that answers from
// saved and with pagePR.
func pageGitHub(t *testing.T, saved ...response) replays {
	t.Helper()
	rp := standIn(t, map[string][]response{"gh": append(saved, pageLook)})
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
		response{Match: []string{"graphql"}, Stdout: `{"data":{"viewer":{"login":"app"}}}`},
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
