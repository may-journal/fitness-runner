package requirements

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func Test0180_1(t *testing.T) {
	t.Run("0180.1.1 a job whose readme-dedupe and readme-judge checks failed", func(t *testing.T) {
		t.Parallel()
		temp := jobPages(t, "readme-dedupe", "readme-judge")
		run := publishJob(t, temp, "readme-dedupe readme-judge", pageLook, response{Match: []string{putFindings}, Stdout: `{"number":4}`})
		sees(t, run.out, run.code, 0)
		calls := strings.Join(run.rp.calls("gh"), "\n")
		for _, want := range []string{`"commit_oid":"` + judgedCommit + `"`, `"type":"embedded_html"`, `readme-dedupe findings`, `readme-judge findings`, `readme-judge-finding-1`} {
			if !strings.Contains(calls, want) {
				t.Errorf("want the published page to hold %s, got gh calls:\n%s", want, calls)
			}
		}
		if n := strings.Count(calls, putFindings); n != 1 {
			t.Errorf("want one page for the job, got %d", n)
		}
		if want := "FITNESS_FINDINGS_URL=" + findingsLink + "\n"; run.env != want {
			t.Errorf("want later steps told of the page with %q, got %q", want, run.env)
		}
	})
	t.Run("0180.1.1 the steps after the page is published, with no earlier comment and with one", func(t *testing.T) {
		t.Parallel()
		published := "FITNESS_FINDINGS_URL=" + findingsLink
		run := runFitnessCI(t, ciStep{file: "fitness-reports", command: "report-outcome", env: []string{"JOB_STATUS=failure", "ALREADY_ANNOTATED=true", published}})
		sees(t, run.summary, run.code, 0, "[Open the findings page]("+findingsLink+")")
		run = commentPages(t, "readme-dedupe", nil, "", published)
		sees(t, run.out, run.code, 0)
		if run.rp.called("gh", "-f body=") {
			t.Errorf("want no comment beside the page, got gh calls %q", run.rp.calls("gh"))
		}
		run = commentPages(t, "readme-dedupe", nil, "[findings page](https://example.com/a/9)\n\n<!-- fitness:findings-pages:fitness -->", published)
		if !run.rp.called("gh", "-X PATCH "+issuesAutoMerge+"/comments/7 -f body=", findingsLink) {
			t.Errorf("want the earlier comment to point at the page, got gh calls %q", run.rp.calls("gh"))
		}
		skipsUploads(t)
	})
	t.Run("0180.1.2 a rerun that drew no page, on a commit with a page, with none, and with one tied to no commit", func(t *testing.T) {
		t.Parallel()
		for listed, want := range map[string]bool{
			stalePage: true,
			"[]":      false,
			`[{"number":4,"name":"findings-fitness","commit_oid":null}]`: false,
		} {
			run := publishJob(t, judgedJob(t, `{"checks": [{"name": "tidy", "ok": true}]}`), "", pageLook, response{Match: []string{"/artifacts?"}, Stdout: listed}, response{Match: []string{putFindings}, Stdout: `{"number":4}`})
			sees(t, run.out, run.code, 0)
			if got := run.rp.called("gh", putFindings, "drew no findings page"); got != want || run.env != "" {
				t.Errorf("listing %q: page replaced = %v, want %v, env %q, gh calls %q", listed, got, want, run.env, run.rp.calls("gh"))
			}
		}
	})
	t.Run("0180.1.2 a rerun that a cancel or failed setup stopped, and one whose failed check drew no page", func(t *testing.T) {
		t.Parallel()
		for _, temp := range []string{t.TempDir(), judgedJob(t, `{"checks": [{"name": "tidy", "ok": false}]}`)} {
			run := publishJob(t, temp, "", pageLook, response{Match: []string{"/artifacts?"}, Stdout: stalePage}, response{Match: []string{putFindings}, Stdout: `{"number":4}`})
			sees(t, run.out, run.code, 0)
			if run.rp.called("gh", putFindings) {
				t.Errorf("want the earlier findings kept, got gh calls %q", run.rp.calls("gh"))
			}
		}
	})
	t.Run("0180.1.2 a green run in a repo without artifacts", func(t *testing.T) {
		t.Parallel()
		run := publishJob(t, judgedJob(t, `{"checks": [{"name": "tidy", "ok": true}]}`), "", response{Match: []string{"/artifacts?"}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1})
		sees(t, run.out, run.code, 0)
		if strings.Contains(run.out, "::notice::") {
			t.Errorf("want no word about a page the run never needed, got %s", run.out)
		}
	})
	t.Run("0180.1.1 a job whose GitHub is busy at the first try", func(t *testing.T) {
		t.Parallel()
		run := publishJob(t, jobPages(t, "readme-dedupe"), "readme-dedupe", pageLook,
			response{Match: []string{putFindings}, Times: 1, Stderr: "gh: Artifact storage is temporarily unavailable (HTTP 503)", Exit: 1},
			response{Match: []string{putFindings}, Stdout: `{"number":4}`})
		sees(t, run.out, run.code, 0)
		if run.env != "FITNESS_FINDINGS_URL="+findingsLink+"\n" {
			t.Errorf("want the second try's page named, got %q", run.env)
		}
	})
}

func Test0180_2(t *testing.T) {
	cases{
		{"a token that only reads, one that cannot read the PR, and a page GitHub finds too large", func(t *testing.T) {
			t.Parallel()
			forbidden := "gh: Resource not accessible by integration (HTTP 403)"
			for _, answers := range [][]response{
				{pageLook, {Match: []string{putFindings}, Stderr: forbidden, Exit: 1}},
				{{Match: []string{"api "}, Stderr: forbidden, Exit: 1}},
				{pageLook, {Match: []string{putFindings}, Stderr: "gh: body exceeds the size limit (HTTP 422)", Exit: 1}},
			} {
				run := publishJob(t, jobPages(t, "readme-dedupe"), "readme-dedupe", answers...)
				sees(t, run.out, run.code, 0, "::notice::", "The findings page was not published")
				if run.env != "" {
					t.Errorf("want no link named after a refusal, got %q", run.env)
				}
			}
			run := commentPages(t, "readme-dedupe", []string{"https://example.com/a/1"}, "")
			linkedOnce(t, postedOnAutoMerge(run.rp, 2), "readme-dedupe", "[findings page](https://example.com/a/1)")
		}},
	}.run(t)
}

func Test0180_3(t *testing.T) {
	cases{
		{"the suite's caller and the router's stacked suite", func(t *testing.T) {
			t.Parallel()
			want := "contents: read|pull-requests: write|issues: read"
			for _, file := range []string{"fitness-suite.yml", "router.yml"} {
				raw, err := os.ReadFile(ciFile(file))
				mustDo(t, err)
				if !strings.Contains(grants(string(raw)), want) {
					t.Errorf("%s does not grant its suite just %s", file, want)
				}
			}
			raw, err := os.ReadFile(ciFile("ci-reusable.yml"))
			mustDo(t, err)
			if regexp.MustCompile(`(?m)^ *permissions:`).Match(raw) {
				t.Error("ci-reusable.yml asks for a permission, which stops the run of a caller that grants less")
			}
		}},
	}.run(t)
}

func Test0180_4(t *testing.T) {
	t.Run("0180.4.1 the scores of two repos' bug sets", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		first := scoreOf(t, dir, "first", bugScore{Fitness: "v1", Bugs: 2, Caught: 1, TestsCaught: 1, Checks: []checkScore{{Check: "cspell", Caught: 1, Failed: 2, Fixes: []int{4177}}}})
		second := scoreOf(t, dir, "second", bugScore{Fitness: "v1", Bugs: 3, Caught: 2, NotScored: 1, Checks: []checkScore{{Check: "cspell", Caught: 1, Failed: 1, Fixes: []int{4178}}}})
		put := "-X PUT repos/" + repoPR + "/pulls/7/artifacts/eval-scores"
		rp := standIn(t, map[string][]response{"gh": {
			{Match: []string{put}, Stdout: `{"number":6}`},
			{Match: []string{"graphql"}, Stdout: `{"data":{"viewer":{"login":"app"}}}`},
			{Match: []string{"/issues/7/comments"}, Stdout: "[]"},
			pageLook,
		}})
		out, code := bugSet(t, dir, rp.env, "", "publish", "--pr="+pagePR.URL(), "--commit="+judgedCommit, first, second)
		sees(t, out, code, 0, pagePR.URL()+"/artifacts/6")
		if !rp.called("gh", put, `"commit_oid":"`+judgedCommit+`"`, "| Scored | 5 |", "| cspell | 2 | 3 |") {
			t.Errorf("want the summed scores tied to %s, got gh calls %q", judgedCommit, rp.calls("gh"))
		}
		if rp.called("gh", put, "4177") || rp.called("gh", put, "first") {
			t.Errorf("a published score must name no scored repo or PR, got gh calls %q", rp.calls("gh"))
		}
	})
	t.Run("0180.4.2 a publish that names a short commit, no PR or no score file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		header, _, _ := strings.Cut(fiFile(t, "../../scripts/bug-set.sh"), "set -eu")
		sees(t, header, 0, 0, "sh scripts/bug-set.sh publish")
		for want, args := range map[string][]string{
			"publish needs --commit=<full commit ID>": {"--pr=" + pagePR.URL(), "--commit=0123456", "score.json"},
			"publish needs --pr=<pull request link>":  {"--commit=" + judgedCommit, "score.json"},
			"name the score files to roll up":         {"--pr=" + pagePR.URL(), "--commit=" + judgedCommit},
		} {
			out, code := bugSet(t, dir, nil, "", append([]string{"publish"}, args...)...)
			sees(t, out, code, 1, want)
		}
	})
}

// judgedCommit is the head commit the job judged, which a later push left
// behind.
const judgedCommit = "9876543210987654321098765432109876543210"

// putFindings is part of the call that publishes job fitness's findings.
const putFindings = "-X PUT repos/" + repoPR + "/pulls/7/artifacts/findings-fitness"

// findingsLink is the link of the page GitHub numbers 4.
const findingsLink = "https://github.com/" + repoPR + "/pull/7/artifacts/4"

// stalePage is GitHub's listing of an earlier run's page for judgedCommit.
const stalePage = `[{"number":4,"name":"findings-fitness","commit_oid":"` + judgedCommit + `"}]`

// judgedJob is the temp folder of a job whose suite wrote record.
func judgedJob(t *testing.T, record string) string {
	t.Helper()
	temp := t.TempDir()
	write(t, filepath.Join(temp, "fitness-performance"), map[string]string{"fitness.json": record})
	return temp
}

// publishJob runs publish-findings in job fitness on pagePR, whose pages are
// in temp, where gh answers with answers.
func publishJob(t *testing.T, temp, pages string, answers ...response) ciRun {
	t.Helper()
	return runFitnessCI(t, ciStep{file: "fitness-reports", command: "publish-findings",
		env:   []string{"PR=7", "COMMIT=" + judgedCommit, "GITHUB_JOB=fitness", "GH_TOKEN=token", "RUNNER_TEMP=" + temp, "FITNESS_FINDINGS_PAGES=" + pages},
		saved: map[string][]response{"gh": answers}})
}

// jobPages draws each check's findings page into a job's reports, as
// draw-findings-pages does, and returns the job's temp folder.
func jobPages(t *testing.T, checks ...string) string {
	t.Helper()
	temp := t.TempDir()
	for _, check := range checks {
		write(t, filepath.Join(temp, "fitness-reports", "findings"), map[string]string{check + ".html": viewPage(t, check)})
	}
	return temp
}

// skipsUploads fails unless the reports action keeps no page as its own
// Actions artifact once the findings are published.
func skipsUploads(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(ciFile("fitness-reports"))
	mustDo(t, err)
	uploads := regexp.MustCompile(`(?m)^ +if: .*FITNESS_FINDINGS_PAGE_\d.*$`).FindAllString(string(raw), -1)
	if len(uploads) != 5 {
		t.Errorf("want five page uploads, got %q", uploads)
	}
	for _, line := range uploads {
		if !strings.Contains(line, "env.FITNESS_FINDINGS_URL == ''") {
			t.Errorf("want the upload skipped once the page is published, got %s", line)
		}
	}
}

// grants is a workflow's lines without comments or indents, joined by |.
func grants(workflow string) string {
	var lines []string
	for _, line := range strings.Split(workflow, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "|")
}
