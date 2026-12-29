package main

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/actions"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

func init() {
	register("comment-findings-pages", "Post or edit the job's comment on pull request PR linking each findings page, from the artifact links in FINDINGS_PAGE_URL_1 on.", nil, commentFindingsPages)
}

// findingsMarker ends the job's findings pages comment on a PR, so a later run
// of the job edits it. It leaves out FITNESS_REPORT_ID, which changes each run.
func findingsMarker() string {
	return "<!-- fitness:findings-pages:" + env("GITHUB_JOB") + " -->"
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
// and only warns when GitHub refuses it. A run that published no page and did
// not finish clean has nothing to say.
func commentFindingsPages(actions.Step, []string) error {
	pr, pages := env("PR"), strings.Fields(env(findingsPages))
	if pr == "" || !hasNews(pages) {
		return nil
	}
	if linkFindingsPages(pr, pages) != nil {
		actions.Warning("GitHub refused the findings pages comment; its answer is above.")
	}
	return nil
}

// hasNews reports whether the job has something for its comment: a page, or a
// clean finish.
func hasNews(pages []string) bool {
	return len(pages) > 0 || env(findingsURL) != "" || finishedClean()
}

// linkFindingsPages writes PR pr's comment for pages. With no page, or a
// published one, it only rewrites an earlier comment, so no link outlives them.
func linkFindingsPages(pr string, pages []string) error {
	marker, text := findingsMarker(), publishedComment(env(findingsURL))
	quiet := len(pages) == 0 || text != ""
	id, err := noteID(pr, marker)
	if err != nil || quiet && id == "" {
		return err
	}
	return writeNewestNote(pr, id, cmp.Or(text, findingsComment(pages, env("REPORTS_URL"))), marker)
}

// writeNewestNote writes the note unless pr has moved past COMMIT, as
// publishNewest does. An older action names no COMMIT, so its note is written.
func writeNewestNote(pr, id, text, marker string) error {
	if commit := env("COMMIT"); commit != "" {
		newest, err := isNewest(pr, commit)
		// A token that cannot read the PR still posts a first note, which
		// hides no newer one.
		if unread := err != nil && id == ""; !newest && !unread {
			return err
		}
	}
	return writeNote(pr, id, text, marker)
}

// isNewest is isHead for the pull request numbered pr in this repo.
func isNewest(pr, commit string) (bool, error) {
	ctx, stop := context.WithTimeout(context.Background(), publishLimit)
	defer stop()
	parsed, err := prartifact.ParsePR(pr, env("GITHUB_REPOSITORY"))
	if err != nil {
		return false, err
	}
	return isHead(ctx, parsed, commit)
}

// publishedComment points an earlier comment at the published page, or is ""
// when no page is.
func publishedComment(page string) string {
	if page == "" {
		return ""
	}
	return "**Fitness findings pages**\n\nThe latest run's findings are on [this pull request's findings page](" + page + ")."
}

// findingsComment lists each page with its link, collapsed like the speed
// comment.
func findingsComment(pages []string, reports string) string {
	if len(pages) == 0 {
		return "**Fitness findings pages**\n\n" + noFindings(env("COMMIT"))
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
