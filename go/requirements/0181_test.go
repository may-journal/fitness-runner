package requirements

import (
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

func Test0181_1(t *testing.T) {
	cases{
		{"one image and one video, read back from the page", func(t *testing.T) {
			dir := pageFiles(t)
			rp := pageGitHub(t,
				response{Match: []string{"uploads.github.com", "name=home.png"}, Stdout: `{"url":"https://github.com/user-attachments/assets/1"}`},
				response{Match: []string{"uploads.github.com", "name=tap.mov"}, Stdout: `{"url":"https://github.com/user-attachments/assets/2"}`},
				response{Match: []string{mediaPut}, Stdout: `{"number":3}`})
			out, code := fitness(t, dir, rp.env, "media", "publish", pagePR.URL(), "home.png=Home, dark mode", "tap.mov")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			page := mediaRead(t, rp)
			for _, want := range []string{
				"Home, dark mode\n\n![Home, dark mode](https://github.com/user-attachments/assets/1)",
				"tap.mov\n\nhttps://github.com/user-attachments/assets/2", "Published at commit " + pageHead + ".",
			} {
				if !strings.Contains(page.Body, want) {
					t.Errorf("the page is missing %q:\n%s", want, page.Body)
				}
			}
			if page.Commit != pageHead {
				t.Errorf("the page is for commit %q, want the head %s", page.Commit, pageHead)
			}
		}},
		{"a real PR named by FITNESS_LIVE_PR, with one image and one real video", func(t *testing.T) {
			pr, dir := realPR(t), t.TempDir()
			f, err := os.Create(filepath.Join(dir, "home.png"))
			mustDo(t, err)
			mustDo(t, errors.Join(png.Encode(f, image.NewGray(image.Rect(0, 0, 160, 120))), f.Close()))
			write(t, dir, map[string]string{"tap.mp4": repoFile(t, "go/requirements/testdata/tap.mp4")})
			out, code := fitness(t, dir, nil, "media", "publish", pr.URL(), "home.png=Test image", "tap.mp4=Test video")
			sees(t, out, code, 0, pr.TabURL())
			page, _, err := prartifact.Read(t.Context(), pr, "screenshots", "")
			mustDo(t, err)
			if !mediaShown.MatchString(page.Body) {
				t.Errorf("the page must show the image, then the video, got:\n%s", page.Body)
			}
		}},
		{"an image and a video over their limits, beside a good image", func(t *testing.T) {
			dir, rp := pageFiles(t), pageGitHub(t)
			mustDo(t, os.Truncate(filepath.Join(dir, "tap.mov"), prartifact.MaxVideoBytes+1))
			out, code := fitness(t, dir, rp.env, "media", "publish", pagePR.URL(), "home.png", "big.png=Too big", "tap.mov")
			sees(t, out, code, 1, "big.png is 10.0 MB, over the 10 MB limit", "tap.mov is 100.0 MB, over the 100 MB limit")
			if calls := rp.calls("gh"); strings.Contains(out, "home.png") || len(calls) > 0 {
				t.Errorf("want only the big files named and no call, got %q after:\n%s", calls, out)
			}
		}},
		{"a file whose name holds an equals sign", func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, map[string]string{"a=b.png": "x"})
			rp := pageGitHub(t,
				response{Match: []string{"uploads.github.com", "name=a%3Db.png"}, Stdout: `{"url":"https://github.com/user-attachments/assets/1"}`},
				response{Match: []string{mediaPut}, Stdout: `{"number":3}`})
			out, code := fitness(t, dir, rp.env, "media", "publish", pagePR.URL(), "a=b.png")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			out, code = fitness(t, dir, rp.env, "media", "publish", pagePR.URL(), "a=b.png=Home")
			sees(t, out, code, 0, pagePR.URL()+"/artifacts/3")
			if !rp.called("gh", mediaPut, `Home\n\n![Home]`) {
				t.Errorf("want the caption Home, got %q", rp.calls("gh"))
			}
		}},
		{"no file, and a PR that is no number or link", func(t *testing.T) {
			dir, rp := pageFiles(t), pageGitHub(t)
			out, code := fitness(t, dir, rp.env, "media", "publish", "7")
			sees(t, out, code, 2, "use fitness media publish <PR> <file[=caption]>...")
			out, code = fitness(t, dir, rp.env, "media", "publish", "seven", "home.png")
			sees(t, out, code, 1, `"seven" is no pull request number`)
		}},
	}.runAlone(t)
}

func Test0181_2(t *testing.T) {
	const upload = "https://i.example.com/home.png"
	cases{
		{"a body that embeds public images in each way Markdown allows", func(t *testing.T) {
			t.Parallel()
			for name, embed := range map[string]string{
				"inline":           "![Home](" + upload + ")",
				"a linked image":   "[![Home [dark]](" + upload + ")](https://example.com)",
				"by reference":     "![Home][home]\n\n[home]: " + upload,
				"by its own label": "![home]\n\n[Home]: <" + upload + ">",
				"an img tag":       "<img width=\"200\"\n src='" + upload + "'>",
				"a video tag":      "<video controls src=" + upload + "></video>",
				"a srcset":         "<picture><source srcset=\"./a.png 1x,\n" + upload + " 2x\"></picture>",
				"a tag with a >":   `<img alt="Home > Settings" src="` + upload + `">`,
				"after named code": "Open with `<!--`.\n\n![Home](" + upload + ")\n\n<!-- a note -->",
				"after a comment":  "<!--\n```\n-->\n\n![Home](" + upload + ")",
			} {
				out, code, _ := mediaJudge(t, true, embed)
				if code != 1 || !strings.Contains(read(out), read("the PR body embeds "+upload)) {
					t.Errorf("%s: exit %d:\n%s", name, code, out)
				}
			}
		}},
		{"a public link no URL parser takes, and a badge's name on another host", func(t *testing.T) {
			t.Parallel()
			for _, link := range []string{"https://i.example.com/100%.png", "//i.example.com/a.png", "https://i.example.com/badge.svg"} {
				out, code, _ := mediaJudge(t, true, "![Home]("+link+")")
				sees(t, out, code, 1, "the PR body embeds "+link)
			}
		}},
		{"a comment posted on a PR, on an issue, and on a public repo's PR", func(t *testing.T) {
			t.Parallel()
			const finding = "this comment embeds " + upload
			for on, want := range map[string]int{"pull": 1, "issues": 0} {
				out, code := mediaPosted(t, true, on, "![Home]("+upload+")")
				if code != want || strings.Contains(read(out), read(finding)) != (want == 1) {
					t.Errorf("a comment on %s: exit %d, want %d:\n%s", on, code, want, out)
				}
			}
			out, code := mediaPosted(t, false, "pull", "![Home]("+upload+")")
			sees(t, out, code, 0, "Passed.")
		}},
		{"a comment, a review comment and a review that each embed one", func(t *testing.T) {
			t.Parallel()
			for _, list := range []string{"issues/1/comments", "pulls/1/comments", "pulls/1/reviews"} {
				out, code, _ := mediaJudge(t, true, "", mediaComment(list, "someone", "![Home]("+upload+")"))
				sees(t, out, code, 1, "the comment https://github.com/"+repoPR+`/pull/1\#c5 embeds `+upload)
			}
			out, code, _ := mediaJudge(t, true, "", mediaComment("issues/1/comments", "github-actions[bot]", "![Home]("+upload+")"))
			sees(t, out, code, 0, "Passed.")
		}},
		{"attachments, files in this repo, badges, and images only named in code", func(t *testing.T) {
			t.Parallel()
			out, code, rp := mediaJudge(t, true, strings.Join([]string{
				"![a](https://github.com/user-attachments/assets/fc3bbe1f)",
				"![b](https://private-user-images.githubusercontent.com/1/2.png?jwt=x)",
				"![c](https://github.com/" + repoPR + "/blob/main/home.png?raw=true)",
				"![d](https://raw.githubusercontent.com/" + repoPR + "/main/home.png)",
				"![e](./home.png)",
				"[![f](https://img.shields.io/badge/build-green)](https://example.com)",
				"![g](https://github.com/other/app/actions/workflows/ci.yml/badge.svg)",
				"`![h](" + upload + ")`",
				"<!-- ![i](" + upload + ") -->",
				"[a link](" + upload + ")",
			}, "\n"))
			sees(t, out, code, 0, "Passed.")
			if rp.called("gh", "--jq .private") {
				t.Errorf("want no other repo looked up, got %q", rp.calls("gh"))
			}
			out, code, _ = mediaJudge(t, true, "````text\n```\n![Home]("+upload+")\n```\n````")
			sees(t, out, code, 0, "Passed.")
		}},
		{"a file in another repo, public, private or unreadable", func(t *testing.T) {
			t.Parallel()
			link := "https://raw.githubusercontent.com/other/app/main/home.png"
			for name, c := range map[string]struct {
				answer response
				code   int
				want   string
			}{
				"public":     {response{Stdout: "false\n"}, 1, "the PR body embeds " + link},
				"private":    {response{Stdout: "true\n"}, 0, "Passed."},
				"not found":  {response{Exit: 1, Stderr: "gh: Not Found (HTTP 404)"}, 0, "Passed."},
				"unreadable": {response{Exit: 1, Stderr: "gh: Validation Failed (HTTP 422)"}, 1, "cannot tell whether the image " + link},
			} {
				c.answer.Match = []string{"--jq .private repos/other/app"}
				out, code, _ := mediaJudge(t, true, "![Home]("+link+")", c.answer)
				if code != c.code || !strings.Contains(read(out), read(c.want)) {
					t.Errorf("%s: exit %d, want %d and %q:\n%s", name, code, c.code, c.want, out)
				}
			}
		}},
		{"comments GitHub will not list", func(t *testing.T) {
			t.Parallel()
			out, code, _ := mediaJudge(t, true, "", response{Match: []string{"issues/1/comments"}, Exit: 1, Stderr: "gh: Validation Failed (HTTP 422)"})
			sees(t, out, code, 1, "cannot read the comments of PR")
		}},
		{"a public repo's PR, whose comments are never read", func(t *testing.T) {
			t.Parallel()
			out, code, rp := mediaJudge(t, false, "![Home]("+upload+")")
			sees(t, out, code, 0, "Passed.")
			if rp.called("gh", "issues/1/comments") {
				t.Errorf("want no comments read, got %q", rp.calls("gh"))
			}
		}},
		{"a private repo's branch, judged before it is pushed", func(t *testing.T) {
			t.Parallel()
			repo := branchRepo(t, nil)
			pr := branchAnswer(t, repo, "test(app): add one file", mediaBody("![Home]("+upload+")"))
			pr.Stdout = strings.Replace(pr.Stdout, "{", `{"private":true,`, 1)
			saved := append(mediaLists(), issuePR(t, 11, planBody("- [x] Write the tests."), "Plan"))
			rp := standIn(t, map[string][]response{"gh": branchGitHub(pr, saved...)})
			out, code := fitness(t, repo, rp.env, "branch-check")
			sees(t, out, code, 1, "the PR body embeds "+upload)
		}},
	}.run(t)
}

// mediaShown matches a page that shows the live test's image, then its video.
var mediaShown = regexp.MustCompile(`Test image\s+!\[Test image\]\(https://github\.com/user-attachments/assets/[\w-]+\)\s+Test video\s+https://github\.com/user-attachments/assets/[\w-]+`)

// mediaPut is part of the call that publishes the screenshots page.
const mediaPut = "-X PUT repos/" + repoPR + "/pulls/7/artifacts/screenshots"

// mediaRead reads the screenshots page back through the shared package, from
// a GitHub that holds what the command sent rp.
func mediaRead(t *testing.T, rp replays) prartifact.Artifact {
	t.Helper()
	page := map[string]any{"number": 3, "name": "screenshots", "updated_at": nil}
	for _, call := range rp.calls("gh") {
		if _, sent, ok := strings.Cut(call, mediaPut+" "); ok {
			mustDo(t, json.Unmarshal([]byte(sent), &page))
		}
	}
	held, err := json.Marshal([]any{page})
	mustDo(t, err)
	pageGitHub(t,
		response{Match: []string{"artifacts?per_page=100&commit_oid=all"}, Stdout: string(held)},
		response{Match: []string{"artifacts/3?per_page=1 --jq .artifact"}, Stdout: strings.Trim(string(held), "[]")})
	a, found, err := prartifact.Read(t.Context(), pagePR, "screenshots", "")
	if err != nil || !found {
		t.Fatalf("Read = %+v, %v, %v", a, found, err)
	}
	return a
}

// mediaBody is a PR description that shows embed under its background.
func mediaBody(embed string) string {
	return strings.Replace(prPR(11), "This change is a test fixture.", "This change is a test fixture.\n\n"+embed, 1)
}

// mediaJudge runs pr-check on PR 1 with embed in its body, in a private or a
// public repo. GitHub answers from saved first, then holds no comments.
func mediaJudge(t *testing.T, private bool, embed string, saved ...response) (string, int, replays) {
	t.Helper()
	saved = append(saved, mediaLists()...)
	rp := standIn(t, map[string][]response{"gh": append(saved, issuePR(t, 11, planPR("- [x] Write the tests."), "Plan"), noChangelogPR)})
	env := actionsEvent(t, "pull_request", map[string]any{
		"action":       "edited",
		"pull_request": map[string]any{"number": 1, "title": "test(app): add one file", "body": mediaBody(embed)},
		"repository":   map[string]any{"private": private},
	})
	out, code := fitness(t, example(t, "happyRepo", nil), append(rp.env, env...), "pr-check")
	return out, code, rp
}

// mediaLists is GitHub holding no comment and no review on PR 1.
func mediaLists() []response {
	return []response{{Match: []string{"issues/1/comments"}}, {Match: []string{"pulls/1/comments"}}, {Match: []string{"pulls/1/reviews"}}}
}

// mediaComment is GitHub holding one comment by author in one of PR 1's lists.
func mediaComment(list, author, body string) response {
	line, _ := json.Marshal(map[string]any{
		"id": 5, "body": body, "author": author, "url": "https://github.com/" + repoPR + "/pull/1#c5",
		"parent": "https://api.github.com/repos/" + repoPR + "/pulls/1",
	})
	return response{Match: []string{list}, Stdout: string(line) + "\n"}
}

// mediaPosted runs comment-check on a new comment holding body, on a pull or
// issues page of a private or a public repo.
func mediaPosted(t *testing.T, private bool, on, body string) (string, int) {
	t.Helper()
	rp := standIn(t, map[string][]response{"gh": {{Match: []string{"api"}}}})
	env := actionsEvent(t, "issue_comment", map[string]any{
		"action": "created", "issue": map[string]any{"number": 9}, "repository": map[string]any{"private": private},
		"comment": map[string]any{"id": 31, "body": body, "html_url": "https://github.com/" + repoPR + "/" + on + "/9#c31", "user": map[string]any{"login": "someone"}},
	})
	return fitness(t, example(t, "happyRepo", nil), append(rp.env, env...), "comment-check")
}
