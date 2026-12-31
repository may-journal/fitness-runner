package requirements

import (
	"path/filepath"
	"strings"
	"testing"
)

func Test0011_1(t *testing.T) {
	cases{
		{"0011.1.1 a command the declaring check fails is denied with its finding", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", targetRepo(t))
			out, code := hookEvent(t, repo, bashEvent("echo forbidden"))
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "failed on this Bash command", "[echo-target]")
		}},
		{"0011.1.1 an installed hook finds the released check that declares the command", func(t *testing.T) {
			t.Parallel()
			script := "python3 - <<'E'\nfor n in range(3):\n    print(n)\nprint('done')\nE"
			out, code := installedHook(t, example(t, "happyRepo", nil), bashEvent(script))
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "no-inline-scripts failed on this Bash command")
		}},
		{"0011.1.2 the check reads the command with its cwd", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", targetRepo(t))
			out, code := hookEvent(t, repo, bashEvent("cd sub && echo forbidden"))
			sees(t, out, code, 0, "saw command cd sub && echo forbidden in "+filepath.Base(repo))
		}},
		{"0011.1.3 a command the check passes runs with no word from the hook", func(t *testing.T) {
			t.Parallel()
			repo, cache := example(t, "happyRepo", targetRepo(t)), t.TempDir()
			// The first event builds the repo's checks, which the hook says.
			hookEventIn(t, repo, cache, bashEvent("echo build"))
			out, code := hookEventIn(t, repo, cache, bashEvent("echo fine"))
			silentPass(t, out, code)
		}},
		{"0011.1.4 a check that finds every JSON file never gets the command", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", targetRepo(t))
			out, _ := hookEvent(t, repo, bashEvent("echo forbidden"))
			if strings.Contains(out, "[every-json]") {
				t.Errorf("want only the declaring check to judge the command:\n%s", out)
			}
		}},
	}.run(t)
}

func Test0011_2(t *testing.T) {
	cases{
		{"0011.2.1 the verdict holds the check's finding on the title and labels", func(t *testing.T) {
			t.Parallel()
			issue := map[string]any{"number": 21, "title": "forbidden plan", "body": planBody("- [ ] Write the tests.")}
			out, code, rp := ghRun(t, "issue-check", "issues", bodyEdit(issue), targetRepo(t), kindGitHub("plan", "Plan"))
			sees(t, out, code, 1, "saw title forbidden plan with labels Plan")
			if !labeledOn(rp, kindIssue, "fitness-invalid") {
				t.Errorf("want fitness-invalid, got gh calls %q", rp.calls("gh"))
			}
		}},
		{"0011.2.2 an issue with no kind label fails only while a finding stands", func(t *testing.T) {
			t.Parallel()
			issue := map[string]any{"number": 21, "title": "forbidden", "body": "Something odd happened.\n"}
			out, code, rp := ghRun(t, "issue-check", "issues", bodyEdit(issue), targetRepo(t), kindGitHub("unlabeled-issue"))
			sees(t, out, code, 1, "saw title forbidden with labels")
			if !commentedOn(rp, kindIssue, "Unlabeled issue needs work") {
				t.Errorf("want an Unlabeled issue verdict, got gh calls %q", rp.calls("gh"))
			}
			issue["title"] = "fine"
			out, code, _ = ghRun(t, "issue-check", "issues", bodyEdit(issue), targetRepo(t), kindGitHub("unlabeled-issue"))
			sees(t, out, code, 0, "has no issue kind label, so it is not checked.")
			// A fixed title flips the verdict an earlier finding left.
			out, code, rp = ghRun(t, "issue-check", "issues", bodyEdit(issue), targetRepo(t), kindGitHub("unlabeled-issue", "fitness", "fitness-invalid"))
			sees(t, out, code, 0, "Passed.")
			if !labeledOn(rp, kindIssue, "fitness-valid") {
				t.Errorf("want fitness-valid once the title is fixed, got gh calls %q", rp.calls("gh"))
			}
		}},
		{"0011.2.3 a title edit alone is judged", func(t *testing.T) {
			t.Parallel()
			out, code, _ := ghRun(t, "issue-check", "issues", titleEdit(), targetRepo(t), kindGitHub("plan", "Plan"))
			sees(t, out, code, 1, "saw title forbidden plan with labels Plan")
		}},
		{"0011.2.4 plan-check skips a title edit alone", func(t *testing.T) {
			t.Parallel()
			out, code, _ := ghRun(t, "plan-check", "issues", titleEdit(), targetRepo(t), kindGitHub("plan", "Plan"))
			sees(t, out, code, 0, "was edited without a body change, so it is not checked.")
		}},
	}.run(t)
}

func Test0011_3(t *testing.T) {
	cases{
		{"0011.3.1 a post the declaring check fails is denied with its finding", func(t *testing.T) {
			t.Parallel()
			repo := ownRepo(t)
			out, code := hookEvent(t, repo, bashEvent("gh issue comment 5 -R o/r --body 'A forbidden word.'"))
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "failed on this GitHub post", "[echo-target]")
		}},
		{"0011.3.2 the check reads the repo the post goes to", func(t *testing.T) {
			t.Parallel()
			repo := ownRepo(t)
			seenPosts(t, repo, map[string]string{
				"gh pr edit 5 --title forbidden":                                                    "o/r with title forbidden",
				"gh pr edit 5 --title forbidden -R O/R":                                             "o/r with title forbidden",
				"GH_REPO=o/r gh pr edit 5 --title forbidden":                                        "o/r with title forbidden",
				"gh api -X PATCH repos/o/r -f description=forbidden":                                "o/r with text forbidden",
				"gh api -X PATCH repos/{owner}/{repo}/issues/5 -f title=forbidden":                  "o/r with title forbidden",
				"gh repo edit o/r --description forbidden":                                          "o/r with text forbidden",
				"gh gist create --desc forbidden README.md":                                         "nowhere with text forbidden",
				"gh api graphql -f query='mutation { createIssue(input: {title: \"forbidden\"}) }'": "nowhere with text mutation",
			})
		}},
		{"0011.3.3 titles, release notes and other texts reach the check", func(t *testing.T) {
			t.Parallel()
			repo := ownRepo(t)
			write(t, repo, map[string]string{"notes.md": "All forbidden.\n", "issue.json": `{"title": "Fine", "labels": ["forbidden"]}` + "\n"})
			seenPosts(t, repo, map[string]string{
				"gh issue edit 5 -R o/r -t forbidden":                              "title forbidden",
				"gh release create v1 -R o/r --title v1 --notes-file notes.md":     "title v1 text All forbidden.",
				"gh release edit v1 -R o/r -n forbidden":                           "text forbidden",
				"gh pr merge 5 -R o/r --squash --subject forbidden":                "title forbidden",
				"gh gist create -f a.md notes.md 2>&1":                             "text All forbidden.",
				"gh api repos/o/r/issues --input issue.json":                       "title Fine text forbidden",
				"cd sub && gh api -X POST repos/o/r/releases -F body=@../notes.md": "text All forbidden.",
			})
		}},
		{"0011.3.3 a GitHub MCP tool's texts reach the check", func(t *testing.T) {
			t.Parallel()
			repo := ownRepo(t)
			for tool, input := range map[string]map[string]any{
				"mcp__github__create_issue":      {"owner": "O", "repo": "R", "title": "forbidden"},
				"mcp__github__push_files":        {"owner": "O", "repo": "R", "files": []map[string]any{{"path": "a.md", "content": "forbidden"}}},
				"mcp__github__create_repository": {"name": "new", "description": "forbidden"},
			} {
				out, code := hookEvent(t, repo, mcpEvent(tool, input))
				sees(t, out, code, 0, `"permissionDecision":"deny"`, "saw post to ", "forbidden")
			}
			out, code := hookEvent(t, repo, mcpEvent("mcp__github__search_issues", map[string]any{"query": "forbidden"}))
			hookSays(t, out, code, "saw post to", false)
		}},
		{"0011.3.4 text the shell builds is marked unread", func(t *testing.T) {
			t.Parallel()
			repo := ownRepo(t)
			seenPosts(t, repo, map[string]string{
				"gh pr edit 5 -R o/r --title \"$TITLE\"":                    "unread",
				"gh pr edit 5 -R o/r --title \"forbidden $TITLE\"":          "unread",
				"make notes | gh release create v1 -R o/r --notes-file -":   "unread",
				"make it | gh api repos/o/r/issues --input -":               "unread",
				"gh api -X PATCH repos/o/r -f description=\"$(cat about)\"": "unread",
			})
			out, code := hookEvent(t, repo, bashEvent("gh api repos/o/r/statuses/abc -f state=success -f target_url=\"$URL\""))
			hookSays(t, out, code, "unread", false)
		}},
		{"0011.3.1 a command that only reads never reaches the check", func(t *testing.T) {
			t.Parallel()
			repo := ownRepo(t)
			for _, command := range []string{
				"gh api -X GET search/issues -f q=forbidden",
				"gh api graphql -f query='query { search(query: \"forbidden\") { issueCount } }'",
				"gh api -X DELETE repos/o/r/issues/comments/9 -f body=forbidden",
				"gh issue list -R o/r --search forbidden",
				"gh pr edit 5 -R o/r --add-label forbidden",
			} {
				out, code := hookEvent(t, repo, bashEvent(command))
				hookSays(t, out, code, "saw post to", false)
			}
		}},
		{"0011.3.1 a repo whose checks can't be listed still judges a post", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": "{ broken"})
			out, code := hookEvent(t, repo, bashEvent("gh pr comment 5 -R o/r --body 'Fine.'"))
			if strings.Contains(out, "panic") || code > 1 {
				t.Errorf("want an answer from the hook, got exit %d:\n%s", code, out)
			}
		}},
	}.run(t)
}

func Test0011_4(t *testing.T) {
	cases{
		{"0011.4.1 GitHub Actions gives the check an issue's title and body", func(t *testing.T) {
			t.Parallel()
			issue := map[string]any{"number": 21, "title": "forbidden plan", "body": planBody("- [ ] Write the tests.")}
			out, code, _ := ghRun(t, "issue-check", "issues", bodyEdit(issue), targetRepo(t), kindGitHub("plan", "Plan"))
			sees(t, out, code, 1, "saw post to may-journal/example with title forbidden plan text ")
		}},
		{"0011.4.2 GitHub Actions gives the check a comment", func(t *testing.T) {
			t.Parallel()
			payload := map[string]any{"action": "created", "issue": map[string]any{"number": 9}, "comment": eventComment("A forbidden word.\n", "dev", "User")}
			out, code, _ := ghRun(t, "comment-check", "issue_comment", payload, targetRepo(t), commentGitHub(""))
			sees(t, out, code, 1, "saw post to may-journal/example with text A forbidden word.")
		}},
	}.run(t)
}

// ownRepo is targetRepo as the checkout of o/r on GitHub, whose own checks
// judge only what goes to that repo.
func ownRepo(t *testing.T) string {
	t.Helper()
	repo := example(t, "happyRepo", targetRepo(t))
	git(t, repo, "remote", "add", "origin", "https://github.com/O/R.git")
	return repo
}

// seenPosts asserts the hook denies each command run in repo, and that
// echo-target saw the post as told.
func seenPosts(t *testing.T, repo string, saw map[string]string) {
	t.Helper()
	for command, want := range saw {
		t.Run(command, func(t *testing.T) {
			out, code := hookEvent(t, repo, bashEvent(command))
			sees(t, out, code, 0, `"permissionDecision":"deny"`, "saw post to ", want)
		})
	}
}

// hookSays asserts whether the hook's answer holds text.
func hookSays(t *testing.T, out string, code int, text string, want bool) {
	t.Helper()
	if code != 0 || strings.Contains(out, text) != want {
		t.Errorf("want %q in the answer: %v, got exit %d:\n%s", text, want, code, out)
	}
}

// titleEdit is the event of a title edit alone to Plan 21.
func titleEdit() map[string]any {
	issue := map[string]any{"number": 21, "title": "forbidden plan", "body": planBody("- [ ] Write the tests.")}
	return map[string]any{"action": "edited", "issue": issue, "changes": map[string]any{"title": map[string]any{"from": "plan"}}}
}

// targetRepo is a repo whose Go check echo-target declares every target and
// fails what holds "forbidden", or a post it can't read whole. Its check
// every-json fails every JSON file.
func targetRepo(t *testing.T) map[string]string {
	t.Helper()
	sdk, err := filepath.Abs("..")
	mustDo(t, err)
	imports := "import (\n\t\"encoding/json\"\n\t\"os\"\n\t\"slices\"\n\t\"strings\"\n\n\t\"github.com/may-journal/fitness-runner/go/check\"\n)\n\n"
	return map[string]string{
		"sub/README.md": "# Sub\n\nA folder.\n",
		"fitness/go.mod": "module example.com/repo/fitness\n\ngo 1.26\n\nrequire github.com/may-journal/fitness-runner/go v0.0.0\n\n" +
			"replace github.com/may-journal/fitness-runner/go => " + sdk + "\n",
		"fitness/echo-target/README.md": "# Echo target\n\nFails a target that holds a forbidden word.\n",
		"fitness/echo-target/main.go": "// Package main fails a target that holds a forbidden word.\npackage main\n\n" + imports +
			"type target struct {\n\tCommand, Cwd, Repo, Title, Text string\n\tLabels []string\n\tUnread *bool\n}\n\n" +
			"var rule = check.Check{Files: `^\\.fitness/targets/(bash-command|issue|post)\\.json$`, Run: func(ctx *check.Context) (check.Result, error) {\n" +
			"\ti := slices.Index(ctx.Args, \"--body-file\")\n\tif i < 0 {\n\t\treturn check.Pass(0), nil\n\t}\n" +
			"\traw, err := os.ReadFile(ctx.Args[i+1])\n\tvar got target\n\tif err == nil {\n\t\terr = json.Unmarshal(raw, &got)\n\t}\n" +
			"\tif err == nil && got.Unread != nil && *got.Unread {\n\t\treturn check.Fail(1, \"saw post to \"+got.Repo+\" unread\"), nil\n\t}\n" +
			"\tif err != nil || !strings.Contains(string(raw), \"forbidden\") {\n\t\treturn check.Pass(1), err\n\t}\n" +
			"\tif got.Unread != nil {\n\t\treturn check.Fail(1, sawPost(got)), nil\n\t}\n" +
			"\tif got.Command != \"\" {\n\t\treturn check.Fail(1, \"saw command \"+got.Command+\" in \"+got.Cwd[strings.LastIndex(got.Cwd, \"/\")+1:]), nil\n\t}\n" +
			"\treturn check.Fail(1, \"saw title \"+got.Title+\" with labels \"+strings.Join(got.Labels, \",\")), nil\n}}\n\n" +
			"// sawPost says what a post holds, on one line.\nfunc sawPost(got target) string {\n" +
			"\tsaw := \"saw post to \" + got.Repo\n\tif got.Repo == \"\" {\n\t\tsaw += \"nowhere\"\n\t}\n\tsaw += \" with\"\n" +
			"\tif got.Title != \"\" {\n\t\tsaw += \" title \" + got.Title\n\t}\n" +
			"\tif got.Text != \"\" {\n\t\tsaw += \" text \" + strings.Join(strings.Fields(got.Text), \" \")\n\t}\n\treturn saw\n}\n\n" +
			"func main() { check.Main(rule) }\n",
		"fitness/every-json/README.md": "# Every JSON\n\nFails every JSON file it finds.\n",
		"fitness/every-json/main.go": "// Package main fails every JSON file it finds.\npackage main\n\n" +
			"import \"github.com/may-journal/fitness-runner/go/check\"\n\n" +
			"var rule = check.Check{Files: `\\.json$`, Run: func(*check.Context) (check.Result, error) {\n" +
			"\treturn check.Fail(1, \"every-json saw a JSON file\"), nil\n}}\n\n" +
			"func main() { check.Main(rule) }\n",
	}
}
