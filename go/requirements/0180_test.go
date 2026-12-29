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
		run := publishJob(t, temp, "readme-dedupe readme-judge", judgedLook, response{Match: []string{putFindings}, Stdout: `{"number":4}`})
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
		tellsSteps(t)
	})
	t.Run("0180.1.2 a clean run on a commit whose PR has a page from the last commit, from this one and from none", func(t *testing.T) {
		t.Parallel()
		for _, tied := range []string{`"` + pageHead + `"`, `"` + judgedCommit + `"`, "null"} {
			run := publishJob(t, judgedJob(t, greenRecord), "", cleanAnswers(listedPage("github-actions[bot]", tied))...)
			sees(t, run.out, run.code, 0)
			if !run.rp.called("gh", putFindings, `"type":"embedded_html"`, `"commit_oid":"`+judgedCommit+`"`, "This commit, 9876543, has no findings from the fitness job.", "tidy", "passed") || run.env != publishedEnv {
				t.Errorf("a page tied to %s: want it to say this commit has no findings, got env %q, gh calls %q", tied, run.env, run.rp.calls("gh"))
			}
		}
	})
	t.Run("0180.1.3 a clean run on a PR with no page", func(t *testing.T) {
		t.Parallel()
		run := publishJob(t, judgedJob(t, greenRecord), "", cleanAnswers("[]")...)
		sees(t, run.out, run.code, 0)
		if !run.rp.called("gh", putFindings, `"type":"embedded_html"`, "has no findings from the fitness job.") || run.env != publishedEnv {
			t.Errorf("want a first page published, got env %q, gh calls %q", run.env, run.rp.calls("gh"))
		}
	})
	t.Run("0180.1.6 a red check that drew no page, and a job that failed after its checks", func(t *testing.T) {
		t.Parallel()
		for want, record := range map[string]string{
			"The fitness job failed on commit 9876543 with no finding to draw.":                 redRecord,
			"Every check passed on commit 9876543, but another step of the fitness job failed.": greenRecord,
		} {
			temp := judgedJob(t, record)
			run := publishJobAs(t, "failure", temp, "", cleanAnswers("[]")...)
			sees(t, run.out, run.code, 0)
			if !run.rp.called("gh", putFindings, want, "/actions/runs/", "tidy") || run.env != publishedEnv {
				t.Errorf("want a page that says %q, got env %q, gh calls %q", want, run.env, run.rp.calls("gh"))
			}
			keepsComment(t, commentPages(t, "", nil, earlierComment, "RUNNER_TEMP="+temp, "JOB_STATUS=failure"))
			run = commentPages(t, "", nil, earlierComment, "RUNNER_TEMP="+temp, "JOB_STATUS=failure", "FITNESS_FINDINGS_URL="+findingsLink)
			if !run.rp.called("gh", "-X PATCH", findingsLink) {
				t.Errorf("want the earlier comment to point at the new page, got gh calls %q", run.rp.calls("gh"))
			}
		}
	})
	t.Run("0180.1.1 a failed check whose page was not drawn, beside one whose page was", func(t *testing.T) {
		t.Parallel()
		temp := jobPages(t, "readme-dedupe")
		write(t, filepath.Join(temp, "fitness-performance"), map[string]string{"fitness.json": wordedRecord})
		run := publishJobAs(t, "failure", temp, "readme-dedupe", cleanAnswers("[]")...)
		sees(t, run.out, run.code, 0)
		if !run.rp.called("gh", putFindings, "readme-dedupe findings", "tidy findings", "go.mod:3: the module is untidy") {
			t.Errorf("want both checks' findings on the page, got gh calls %q", run.rp.calls("gh"))
		}
	})
	t.Run("0180.1.2 a clean run with checks that were skipped and never ran", func(t *testing.T) {
		t.Parallel()
		record := `{"checks": [{"name": "tidy", "ok": true, "filesChecked": -1}, {"name": "slow", "ok": true, "filesChecked": -1, "notStarted": true}]}`
		run := publishJob(t, judgedJob(t, record), "", cleanAnswers("[]")...)
		if !run.rp.called("gh", putFindings, "skipped", "not run") || run.rp.called("gh", putFindings, "passed") {
			t.Errorf("want no check that judged nothing shown as passed, got gh calls %q", run.rp.calls("gh"))
		}
	})
	t.Run("0180.1.4 a job that a cancel or failed setup stopped", func(t *testing.T) {
		t.Parallel()
		for _, job := range [][2]string{{t.TempDir(), "cancelled"}, {t.TempDir(), "success"}, {judgedJob(t, greenRecord), "cancelled"}} {
			run := publishJobAs(t, job[1], job[0], "", cleanAnswers(listedPage("github-actions[bot]", "null"))...)
			keepsPage(t, run)
			keepsComment(t, commentPages(t, "", nil, earlierComment, "RUNNER_TEMP="+job[0], "JOB_STATUS="+job[1]))
		}
	})
	t.Run("0180.1.5 a late run for an older commit, clean and with findings", func(t *testing.T) {
		t.Parallel()
		for pages, temp := range map[string]string{"": judgedJob(t, greenRecord), "readme-dedupe": jobPages(t, "readme-dedupe")} {
			run := publishJob(t, temp, pages, response{Match: []string{"/artifacts?"}, Stdout: listedPage("github-actions[bot]", `"`+pageHead+`"`)}, workflowAccount, pageLook)
			sees(t, run.out, run.code, 0, "::notice::", "has moved from 9876543")
			keepsPage(t, run)
			for _, note := range []string{"", earlierComment} {
				run = commentPages(t, pages, nil, note, "RUNNER_TEMP="+temp, "COMMIT="+judgedCommit, "FITNESS_MERGEABLE_WAIT=1ms")
				keepsComment(t, run)
				if moved := strings.Contains(run.out, "has moved from 9876543"); moved != (pages+note != "") {
					t.Errorf("pages %q, note %q: want a notice only when there was something to write, got %s", pages, note, run.out)
				}
			}
		}
	})
	t.Run("0180.1.2 a clean run on the PR's head whose earlier findings are in a comment", func(t *testing.T) {
		t.Parallel()
		run := commentPages(t, "", nil, earlierComment, "RUNNER_TEMP="+judgedJob(t, greenRecord), "COMMIT="+pageHead)
		sees(t, run.out, run.code, 0)
		if !run.rp.called("gh", "-X PATCH", "has no findings from the fitness job.") {
			t.Errorf("want the comment to say this commit has no findings, got gh calls %q", run.rp.calls("gh"))
		}
	})
	t.Run("0180.1.1 a job whose GitHub still shows the head before its push", func(t *testing.T) {
		t.Parallel()
		stale := pageLook
		stale.Times = 2
		run := publishJob(t, jobPages(t, "readme-dedupe"), "readme-dedupe", response{Match: []string{putFindings}, Stdout: `{"number":4}`}, stale, judgedLook)
		sees(t, run.out, run.code, 0)
		if run.env != "FITNESS_FINDINGS_URL="+findingsLink+"\n" {
			t.Errorf("want the page published once GitHub shows the push, got %q", run.env)
		}
	})
	t.Run("0180.1.2 a clean run in a repo without artifacts, and one whose page GitHub refuses", func(t *testing.T) {
		t.Parallel()
		refused := response{Match: []string{"/artifacts"}, Stderr: "gh: Not Found (HTTP 404)", Exit: 1}
		run := publishJob(t, judgedJob(t, greenRecord), "", refused, judgedLook)
		sees(t, run.out, run.code, 0)
		if strings.Contains(run.out, "::notice::") {
			t.Errorf("want no word about a page the run never needed, got %s", run.out)
		}
		forbidden := response{Match: []string{"api "}, Stderr: "gh: Resource not accessible by integration (HTTP 403)", Exit: 1}
		run = publishJob(t, judgedJob(t, greenRecord), "", forbidden)
		sees(t, run.out, run.code, 0)
		if strings.Contains(run.out, "::notice::") {
			t.Errorf("want no word from a clean run whose token cannot read the PR, got %s", run.out)
		}
		refused.Match = []string{putFindings}
		run = publishJob(t, judgedJob(t, greenRecord), "", append([]response{refused}, cleanAnswers("[]")...)...)
		sees(t, run.out, run.code, 0)
		if strings.Contains(run.out, "::notice::") || run.env != "" {
			t.Errorf("want no word about a clean page GitHub refuses, got %s", run.out)
		}
	})
	t.Run("0180.1.1 a job whose GitHub is busy at the first try", func(t *testing.T) {
		t.Parallel()
		run := publishJob(t, jobPages(t, "readme-dedupe"), "readme-dedupe", judgedLook,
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
				{judgedLook, {Match: []string{putFindings}, Stderr: forbidden, Exit: 1}},
				{{Match: []string{"api "}, Stderr: forbidden, Exit: 1}},
				{judgedLook, {Match: []string{putFindings}, Stderr: "gh: body exceeds the size limit (HTTP 422)", Exit: 1}},
			} {
				run := publishJob(t, jobPages(t, "readme-dedupe"), "readme-dedupe", answers...)
				sees(t, run.out, run.code, 0, "::notice::", "The findings page was not published")
				if run.env != "" {
					t.Errorf("want no link named after a refusal, got %q", run.env)
				}
			}
			run := commentPages(t, "readme-dedupe", []string{"https://example.com/a/1"}, "")
			linkedOnce(t, postedOnAutoMerge(run.rp, 2), "readme-dedupe", "[findings page](https://example.com/a/1)")
			run = runFitnessCI(t, ciStep{file: "fitness-reports", command: "comment-findings-pages",
				env:   []string{"PR=2", "COMMIT=" + judgedCommit, "GITHUB_JOB=fitness", "BOT=github-actions[bot]", "GH_TOKEN=token", "FITNESS_FINDINGS_PAGES=readme-dedupe", "FINDINGS_PAGE_URL_1=https://example.com/a/1"},
				saved: map[string][]response{"gh": {{Match: []string{"/pulls/2"}, Stderr: forbidden, Exit: 1}, {Match: []string{"api "}}}}})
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

// greenRecord is the performance record of a suite whose one check passed.
const greenRecord = `{"checks": [{"name": "tidy", "ok": true}]}`

// redRecord is the performance record of a suite whose one check failed.
const redRecord = `{"checks": [{"name": "tidy", "ok": false}]}`

// wordedRecord is the performance record of a suite that failed two checks, with
// the findings of the one that has no page.
const wordedRecord = `{"checks": [{"name": "readme-dedupe", "ok": false}, {"name": "tidy", "ok": false, "findings": [{"file": "go.mod", "line": 3, "rule": "tidy", "message": "the module is untidy"}]}]}`

// publishedEnv tells the later steps of the published page.
const publishedEnv = "FITNESS_FINDINGS_URL=" + findingsLink + "\n"

// earlierComment is the job's comment from an earlier run, in the fallback.
const earlierComment = "[findings page](https://example.com/a/9)\n\n<!-- fitness:findings-pages:fitness -->"

// judgedLook is GitHub showing judgedCommit as pagePR's head.
var judgedLook = response{Match: pageLook.Match, Stdout: strings.Replace(pageLook.Stdout, pageHead, judgedCommit, 1)}

// workflowAccount is GitHub naming the account of a workflow's own token.
var workflowAccount = response{Match: []string{"graphql"}, Stdout: `{"data":{"viewer":{"login":"github-actions[bot]"}}}`}

// listedPage is GitHub's listing of job fitness's page by login, whose newest
// version is tied to the JSON commit tied.
func listedPage(login, tied string) string {
	return `[{"number":4,"name":"findings-fitness","commit_oid":` + tied + `,"creator":{"login":"` + login + `"}}]`
}

// cleanAnswers is GitHub listing listed on pagePR at judgedCommit and taking a
// new page.
func cleanAnswers(listed string) []response {
	return []response{{Match: []string{"/artifacts?"}, Stdout: listed}, {Match: []string{putFindings}, Stdout: `{"number":4}`}, workflowAccount, judgedLook}
}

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
	return publishJobAs(t, "success", temp, pages, answers...)
}

// publishJobAs is publishJob in a job whose status so far is status.
func publishJobAs(t *testing.T, status, temp, pages string, answers ...response) ciRun {
	t.Helper()
	return runFitnessCI(t, ciStep{file: "fitness-reports", command: "publish-findings",
		env:   []string{"PR=7", "COMMIT=" + judgedCommit, "JOB_STATUS=" + status, "FITNESS_MERGEABLE_WAIT=1ms", "GITHUB_JOB=fitness", "GH_TOKEN=token", "RUNNER_TEMP=" + temp, "FITNESS_FINDINGS_PAGES=" + pages},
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

// tellsSteps fails unless the reports action tells its page and comment steps
// which commit the job judged and how the job ended.
func tellsSteps(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(ciFile("fitness-reports"))
	mustDo(t, err)
	told := func(line string) int { return strings.Count(string(raw), line) }
	if told("COMMIT: ${{ github.event.pull_request.head.sha }}") != 2 || told("JOB_STATUS: ${{ inputs.job-status }}") != 3 {
		t.Error("want the page and comment steps told the head commit and the job's status")
	}
}

// keepsPage fails when run published a page or named one.
func keepsPage(t *testing.T, run ciRun) {
	t.Helper()
	sees(t, run.out, run.code, 0)
	if run.rp.called("gh", "-X PUT") || run.env != "" {
		t.Errorf("want the page as it was, got env %q, gh calls %q", run.env, run.rp.calls("gh"))
	}
}

// keepsComment fails when run posted or edited a comment.
func keepsComment(t *testing.T, run ciRun) {
	t.Helper()
	sees(t, run.out, run.code, 0)
	if run.rp.called("gh", "-f body=") {
		t.Errorf("want the comment as it was, got gh calls %q", run.rp.calls("gh"))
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
