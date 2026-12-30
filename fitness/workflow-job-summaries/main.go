// Command workflow-job-summaries holds one rule: each workflow job that runs steps
// writes a job summary.
//
// It reads each workflow in .github/workflows and fails one whose jobs with
// steps outnumber its lines that write GITHUB_STEP_SUMMARY. To fix one, give
// the job a step that writes its outcome to the summary, as ci-reusable does.
package main

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/may-journal/fitness-runner/go/check"
)

// steps matches a job's steps key.
var steps = regexp.MustCompile(`(?m)^\s+steps:`)

// Rule is the check.
var Rule = check.Check{Files: `^\.github/workflows/[^/]+\.yml$`, Run: run}

func main() { check.Main(Rule) }

func run(ctx *check.Context) (check.Result, error) {
	files := workflows(ctx)
	var found []check.Finding
	if len(files) == 0 {
		found = append(found, check.Finding{Rule: "reads-workflows", Message: "found no workflow, so its scan is broken",
			Fix: "read them from where they live now"})
	}
	for _, f := range files {
		text, err := ctx.Read(f)
		if err != nil {
			return check.Result{}, err
		}
		found = append(found, summaries(f, text)...)
	}
	return check.Found(len(files), found...), nil
}

// workflows lists the workflow files.
func workflows(ctx *check.Context) []string {
	var out []string
	for _, f := range ctx.Files(".yml") {
		if path.Dir(f) == ".github/workflows" {
			out = append(out, f)
		}
	}
	return out
}

// summaries fails a workflow whose jobs with steps outnumber its lines that
// write the job summary.
func summaries(f, text string) []check.Finding {
	jobs := len(steps.FindAllString(text, -1))
	written := strings.Count(text, "GITHUB_STEP_SUMMARY")
	if written >= jobs {
		return nil
	}
	return []check.Finding{{File: f, Rule: "job-summary",
		Message: fmt.Sprintf("%d jobs run steps, and only %d lines write GITHUB_STEP_SUMMARY", jobs, written),
		Fix:     "give each job a step that writes its outcome to the job summary"}}
}
