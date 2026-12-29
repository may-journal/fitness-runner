package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/boxes"
	"github.com/may-journal/fitness-runner/go/internal/findings"
	"github.com/may-journal/fitness-runner/go/pkg/actions"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

func init() {
	register("publish-findings", "Publish the job's findings, or how its run ended, as one HTML pull request artifact on PR, tied to COMMIT, naming its link for the later steps. A refusal leaves the findings to the comment.", nil, publishFindings)
}

// findingsURL names the env variable holding the published page's link. While
// it is empty, the later steps upload each page and link it from a comment.
const findingsURL = "FITNESS_FINDINGS_URL"

// publishLimit bounds the whole publish, so a stalled GitHub never holds a job.
const publishLimit = time.Minute

// noFindings is all a page or comment says once the job judged commit clean.
func noFindings(commit string) string {
	subject := "This commit"
	if commit != "" {
		subject = fmt.Sprintf("This commit, %.7s,", commit)
	}
	return subject + " has no findings from the " + env("GITHUB_JOB") + " job."
}

// publishFindings publishes the job's page and never fails the job. A caller
// that grants no write, and a Dependabot token, both end in the fallback.
func publishFindings(actions.Step, []string) error {
	if env("PR") == "" {
		return nil
	}
	ctx, stop := context.WithTimeout(context.Background(), publishLimit)
	defer stop()
	link, err := publishJobFindings(ctx, strings.Fields(env(findingsPages)))
	if err != nil {
		actions.Notice("The findings page was not published as a pull request artifact, so its fallback applies: " + err.Error())
	}
	if link == "" {
		return nil
	}
	return actions.Env(findingsURL, link)
}

// publishJobFindings publishes checks' findings, or how the run ended when it
// drew none, and returns the link. It is "" when no page was written.
func publishJobFindings(ctx context.Context, checks []string) (string, error) {
	pr, err := prartifact.ParsePR(env("PR"), env("GITHUB_REPOSITORY"))
	if err != nil {
		return "", err
	}
	d := prartifact.Document{Name: "findings-" + env("GITHUB_JOB"), HTML: true, Commit: env("COMMIT")}
	if d.Commit == "" {
		return "", errors.New("COMMIT names no commit")
	}
	pages, err := findingsOf(checks)
	switch {
	case err != nil:
		return "", err
	case len(pages) == 0:
		return publishSummary(ctx, pr, d)
	}
	return publishPages(ctx, pr, d, pages)
}

// publishPages publishes every check's page as one.
func publishPages(ctx context.Context, pr prartifact.PR, d prartifact.Document, pages []findings.Page) (string, error) {
	page, err := findings.Join(d.Name, pages)
	if err != nil {
		return "", err
	}
	d.Body = string(page)
	return publishNewest(ctx, pr, d)
}

// publishSummary publishes how the run ended, unless it judged nothing. A
// refusal needs no notice, since there is no finding to fall back to.
func publishSummary(ctx context.Context, pr prartifact.PR, d prartifact.Document) (string, error) {
	record, ok := judged()
	if !ok {
		return "", nil
	}
	var page strings.Builder
	if err := findings.WriteSummary(&page, runSummary(record, d.Commit)); err != nil {
		return "", err
	}
	d.Body = page.String()
	link, err := publishNewest(ctx, pr, d)
	if errors.Is(err, prartifact.ErrUnavailable) {
		return "", nil
	}
	return link, err
}

// judged returns the job's performance record, and false when the job was
// cancelled or its suite wrote none.
func judged() (boxes.Report, bool) {
	data, err := os.ReadFile(performanceRecord("fitness.json"))
	if err != nil || env("JOB_STATUS") == "cancelled" {
		return boxes.Report{}, false
	}
	record, err := boxes.Parse(data)
	return record, err == nil
}

// endOf is how c ended, as the run's own table shows it.
func endOf(c boxes.Check) string {
	switch {
	case c.NotStarted:
		return "not run"
	case c.TimedOut:
		return "timed out"
	case !c.Ok:
		return "failed"
	case c.FilesChecked < 0:
		return "skipped"
	}
	return "passed"
}

// runSummary says how the run that judged commit ended, over its checks. A
// failed one links the run, whose log holds the cause.
func runSummary(record boxes.Report, commit string) findings.Summary {
	s := findings.Summary{Title: "Fitness findings", Text: noFindings(commit)}
	for _, c := range record.Checks {
		s.Checks = append(s.Checks, findings.Result{Name: c.Name, Ended: endOf(c), Ms: c.Ms})
	}
	if finishedClean() {
		return s
	}
	s.Text = fmt.Sprintf("The %s job failed on commit %.7s with no finding to draw.", env("GITHUB_JOB"), commit)
	if judgedGreen() {
		s.Text = fmt.Sprintf("Every check passed on commit %.7s, but another step of the %s job failed.", commit, env("GITHUB_JOB"))
	}
	s.RunURL = fmt.Sprintf("%s/%s/actions/runs/%s", env("GITHUB_SERVER_URL"), env("GITHUB_REPOSITORY"), env("GITHUB_RUN_ID"))
	return s
}

// publishNewest publishes d and returns its link, or "" when the pull request
// has moved past d's commit. A late run must not hide a newer page.
func publishNewest(ctx context.Context, pr prartifact.PR, d prartifact.Document) (string, error) {
	newest, err := isHead(ctx, pr, d.Commit)
	if err != nil || !newest {
		return "", err
	}
	a, err := prartifact.Publish(ctx, pr, d)
	return a.URL, err
}

// isHead reports whether commit is pr's head, and says so when it is not.
func isHead(ctx context.Context, pr prartifact.PR, commit string) (bool, error) {
	pull, err := settledHead(ctx, pr, commit)
	if err != nil || pull.Head == commit {
		return err == nil, err
	}
	actions.Notice(fmt.Sprintf("The pull request has moved from %.7s to %.7s, so this run leaves its findings as they are.", commit, pull.Head))
	return false, nil
}

// settledHead looks at pr until its head is commit, for some seconds, since
// GitHub can go on showing the head before a push.
func settledHead(ctx context.Context, pr prartifact.PR, commit string) (prartifact.Pull, error) {
	pull, err := prartifact.Look(ctx, pr)
	for tries := 0; err == nil && pull.Head != commit && tries < 5; tries++ {
		time.Sleep(mergeableWait())
		pull, err = prartifact.Look(ctx, pr)
	}
	return pull, err
}

// finishedClean reports whether the job finished with every check green. One
// that failed or was cancelled elsewhere has not.
func finishedClean() bool {
	status := env("JOB_STATUS")
	return (status == "" || status == "success") && judgedGreen()
}

// judgedGreen reports whether the performance record says every check passed.
// A cancelled run, or one whose setup failed, wrote no record and judged nothing.
func judgedGreen() bool {
	data, err := os.ReadFile(performanceRecord("fitness.json"))
	if err != nil {
		return false
	}
	record, err := boxes.Parse(data)
	red := func(c boxes.Check) bool { return !c.Ok }
	return err == nil && len(record.Checks) > 0 && !slices.ContainsFunc(record.Checks, red)
}

// findingsOf returns each drawn check's page, then a page in words for each
// failed check nothing drew. The run's own findings never go missing that way.
func findingsOf(drawn []string) ([]findings.Page, error) {
	var pages []findings.Page
	for _, check := range drawn {
		page, err := os.ReadFile(findingsFile(check))
		if err != nil {
			return nil, err
		}
		pages = append(pages, findings.Page{Check: check, HTML: page})
	}
	inWords, err := worded(drawn)
	return append(pages, inWords...), err
}

// worded writes a page in words for each failed check outside drawn, from the
// findings the performance record kept.
func worded(drawn []string) ([]findings.Page, error) {
	record, _ := judged()
	left := slices.DeleteFunc(record.Checks, func(c boxes.Check) bool { return len(c.Findings) == 0 || slices.Contains(drawn, c.Name) })
	pages := make([]findings.Page, len(left))
	for i, c := range left {
		var page bytes.Buffer
		if err := findings.WriteWords(&page, c.Name, c.Findings); err != nil {
			return nil, err
		}
		pages[i] = findings.Page{Check: c.Name, HTML: page.Bytes()}
	}
	return pages, nil
}

// findingsFile is where the job keeps the page of the check named name.
func findingsFile(name string) string {
	return filepath.Join(env("RUNNER_TEMP"), "fitness-reports", "findings", name+".html")
}
