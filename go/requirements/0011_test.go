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

// titleEdit is the event of a title edit alone to Plan 21.
func titleEdit() map[string]any {
	issue := map[string]any{"number": 21, "title": "forbidden plan", "body": planBody("- [ ] Write the tests.")}
	return map[string]any{"action": "edited", "issue": issue, "changes": map[string]any{"title": map[string]any{"from": "plan"}}}
}

// targetRepo is a repo whose Go check echo-target declares both targets and
// fails what holds "forbidden". Its check every-json fails every JSON file.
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
			"type target struct {\n\tCommand, Cwd, Title string\n\tLabels []string\n}\n\n" +
			"var rule = check.Check{Files: `^\\.fitness/targets/(bash-command|issue)\\.json$`, Run: func(ctx *check.Context) (check.Result, error) {\n" +
			"\ti := slices.Index(ctx.Args, \"--body-file\")\n\tif i < 0 {\n\t\treturn check.Pass(0), nil\n\t}\n" +
			"\traw, err := os.ReadFile(ctx.Args[i+1])\n\tvar got target\n\tif err == nil {\n\t\terr = json.Unmarshal(raw, &got)\n\t}\n" +
			"\tif err != nil || !strings.Contains(string(raw), \"forbidden\") {\n\t\treturn check.Pass(1), err\n\t}\n" +
			"\tif got.Command != \"\" {\n\t\treturn check.Fail(1, \"saw command \"+got.Command+\" in \"+got.Cwd[strings.LastIndex(got.Cwd, \"/\")+1:]), nil\n\t}\n" +
			"\treturn check.Fail(1, \"saw title \"+got.Title+\" with labels \"+strings.Join(got.Labels, \",\")), nil\n}}\n\n" +
			"func main() { check.Main(rule) }\n",
		"fitness/every-json/README.md": "# Every JSON\n\nFails every JSON file it finds.\n",
		"fitness/every-json/main.go": "// Package main fails every JSON file it finds.\npackage main\n\n" +
			"import \"github.com/may-journal/fitness-runner/go/check\"\n\n" +
			"var rule = check.Check{Files: `\\.json$`, Run: func(*check.Context) (check.Result, error) {\n" +
			"\treturn check.Fail(1, \"every-json saw a JSON file\"), nil\n}}\n\n" +
			"func main() { check.Main(rule) }\n",
	}
}
