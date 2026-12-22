package main

import (
	"context"
	"errors"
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
	register("publish-findings", "Publish the job's findings pages as one pull request artifact on PR, tied to COMMIT, naming its link for the later steps. A refusal leaves the pages to the comment.", nil, publishFindings)
}

// findingsURL names the env variable holding the published page's link. While
// it is empty, the later steps upload each page and link it from a comment.
const findingsURL = "FITNESS_FINDINGS_URL"

// publishLimit bounds the whole publish, so a stalled GitHub never holds a job.
const publishLimit = time.Minute

// noFindings replaces a page whose commit a later run found clean. An artifact
// keeps its first type, so it is HTML too.
const noFindings = "<!doctype html>\n<html lang=\"en\">\n<head><meta charset=\"utf-8\"><title>Fitness findings</title></head>\n" +
	"<body><p>The latest run on this commit drew no findings page.</p></body>\n</html>\n"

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

// publishJobFindings publishes checks' pages and returns the link, or "" when
// there is nothing to show.
func publishJobFindings(ctx context.Context, checks []string) (string, error) {
	pr, err := prartifact.ParsePR(env("PR"), env("GITHUB_REPOSITORY"))
	if err != nil {
		return "", err
	}
	d := prartifact.Document{Name: "findings-" + env("GITHUB_JOB"), Body: noFindings, HTML: true, Commit: env("COMMIT")}
	if d.Commit == "" {
		return "", errors.New("COMMIT names no commit")
	}
	if len(checks) == 0 {
		return "", clearFindings(ctx, pr, d)
	}
	page, err := joinFindings(d.Name, checks)
	if err != nil {
		return "", err
	}
	d.Body = string(page)
	a, err := prartifact.Publish(ctx, pr, d)
	return a.URL, err
}

// clearFindings replaces an earlier run's page for the same commit with d, once
// this run judged every check green. Where artifacts are unavailable, no page
// can be stale.
func clearFindings(ctx context.Context, pr prartifact.PR, d prartifact.Document) error {
	if !judgedGreen() {
		return nil
	}
	listed, err := prartifact.ListAt(ctx, pr, d.Commit)
	stale := func(a prartifact.Artifact) bool { return a.Name == d.Name && a.Commit == d.Commit }
	if slices.ContainsFunc(listed, stale) {
		_, err = prartifact.Publish(ctx, pr, d)
	}
	if errors.Is(err, prartifact.ErrUnavailable) {
		return nil
	}
	return err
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

// joinFindings reads each check's drawn page and joins them under title.
func joinFindings(title string, checks []string) ([]byte, error) {
	var pages []findings.Page
	for _, check := range checks {
		page, err := os.ReadFile(findingsFile(check))
		if err != nil {
			return nil, err
		}
		pages = append(pages, findings.Page{Check: check, HTML: page})
	}
	return findings.Join(title, pages)
}

// findingsFile is where the job keeps the page of the check named name.
func findingsFile(name string) string {
	return filepath.Join(env("RUNNER_TEMP"), "fitness-reports", "findings", name+".html")
}
