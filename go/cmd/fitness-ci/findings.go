package main

import (
	"fmt"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/actions"
)

func init() {
	register("comment-findings-pages", "Post or edit the job's comment on pull request PR linking each findings page, from the artifact links in FINDINGS_PAGE_URL_1 on.", nil, commentFindingsPages)
}

// findingsMarker ends the job's findings pages comment on a PR. A later run
// of the job edits it, and two jobs never overwrite each other's.
func findingsMarker() string {
	job := env("GITHUB_JOB")
	if id := env("FITNESS_REPORT_ID"); id != "" {
		job += "-" + id
	}
	return "<!-- fitness:findings-pages:" + job + " -->"
}

// findingsPage prefixes the env variables naming the pages kept as their own
// artifacts, FITNESS_FINDINGS_PAGE_1 on, since a composite action cannot loop.
const findingsPage = "FITNESS_FINDINGS_PAGE"

// maxFindingsPages is how many pages a job keeps as their own artifacts. The
// rest stay in the reports artifact.
const maxFindingsPages = 5

// nameFindingsPages names the first pages drawn, one variable each, for the
// upload steps that keep them.
func nameFindingsPages(drawn []string) error {
	for i, name := range drawn[:min(len(drawn), maxFindingsPages)] {
		if err := actions.Env(fmt.Sprintf("%s_%d", findingsPage, i+1), name); err != nil {
			return err
		}
	}
	return nil
}

// commentFindingsPages links each failed check's page from one PR comment,
// and only warns when GitHub refuses it.
func commentFindingsPages(actions.Step, []string) error {
	if pr := env("PR"); pr != "" && linkFindingsPages(pr, strings.Fields(env(findingsPages))) != nil {
		actions.Warning("GitHub refused the findings pages comment; its answer is above.")
	}
	return nil
}

// linkFindingsPages writes PR pr's comment for pages. With no page it posts
// none, but rewrites an earlier one so its links never outlive the findings.
func linkFindingsPages(pr string, pages []string) error {
	marker := findingsMarker()
	id, err := noteID(pr, marker)
	if err != nil || len(pages) == 0 && id == "" {
		return err
	}
	return writeNote(pr, id, findingsComment(pages, env("REPORTS_URL")), marker)
}

// findingsComment lists each page with its link, collapsed like the speed
// comment.
func findingsComment(pages []string, reports string) string {
	if len(pages) == 0 {
		return "**Fitness findings pages**\n\nThe latest run drew no findings page."
	}
	var rows strings.Builder
	for i, name := range pages {
		rows.WriteString("| " + name + " | " + pageLink(name, i, reports) + " |\n")
	}
	checks := "1 failed check sets"
	if len(pages) > 1 {
		checks = fmt.Sprintf("%d failed checks set", len(pages))
	}
	return "**Fitness findings pages**\n\n" + checks + " findings. Each page shows the flagged lines before and after `--fix`.\n\n" +
		"<details>\n<summary>Open a findings page</summary>\n\n| Check | Page |\n| --- | --- |\n" + rows.String() +
		"\nLinks open for people who can read this repo and expire with the run's artifacts.\n\n</details>"
}

// pageLink is the i-th page's own artifact link from FINDINGS_PAGE_URL_<i+1>.
// A page past the cap, or one whose upload failed, links the reports instead.
func pageLink(name string, i int, reports string) string {
	url := env(fmt.Sprintf("FINDINGS_PAGE_URL_%d", i+1))
	switch {
	case i < maxFindingsPages && url != "":
		return "[findings page](" + url + ")"
	case reports != "":
		return "`findings/" + name + ".html` in the [reports](" + reports + ")"
	}
	return "`findings/" + name + ".html` in the reports"
}
