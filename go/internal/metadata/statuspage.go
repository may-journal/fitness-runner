package metadata

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// statusPage is the artifact that `fitness status publish` keeps on a PR.
const statusPage = "status"

// prJudgments judges a PR on GitHub by its links and its pages, side by side. A
// push judges the links alone, since it goes out before a page can show it.
func prJudgments(t target, gh aftereffect.Client, b blobChecker) []string {
	page := beside(func() []string { return newPagesOnly(statusEntry, t.CreatedAt, pageErrors(t, gh, b)) })
	open := beside(func() []string { return newPagesOnly(reviewEntry, t.CreatedAt, openFindings(t, gh)) })
	return slices.Concat(prLinks(t, gh, b), page(), open())
}

// pageErrors judges the status page of an agent's PR. A person or the org's
// automation keeps no page, so their PRs pass.
func pageErrors(t target, gh aftereffect.Client, b blobChecker) []string {
	if t.Author != agentAccount {
		return nil
	}
	pr := prartifact.PR{Repo: gh.Repo(), Number: t.Number}
	pull, err := prartifact.Look(context.Background(), pr)
	if err != nil {
		return []string{pageReadFailure(err)}
	}
	page, found, err := readPage(context.Background(), pr, t.Author, pull.Head)
	switch {
	case err != nil:
		return []string{pageReadFailure(err)}
	case !found:
		return []string{"the PR has no status page; " + publishFix(pr) + ", which also reruns this check"}
	}
	return append(staleErrors(pr, page.Commit, pull.Head), b.pageText(page.Body)...)
}

// pageReadFailure is the line for a status page that could not be read.
func pageReadFailure(err error) string {
	return readFailure(fmt.Sprintf("cannot read the PR's status page: %v", err), err)
}

// staleErrors refuses a page that names a commit other than head.
func staleErrors(pr prartifact.PR, commit, head string) []string {
	if commit == head {
		return nil
	}
	return []string{fmt.Sprintf("the status page is out of date: it names %s and the head is %.7s; %s, which also reruns this check", shortCommit(commit), head, publishFix(pr))}
}

// shortCommit is commit as a finding names it.
func shortCommit(commit string) string {
	if commit == "" {
		return "no commit"
	}
	return fmt.Sprintf("%.7s", commit)
}

// readPage is author's status page on pr, whichever commit it names. Another
// account's page never counts, since author could not update it.
func readPage(ctx context.Context, pr prartifact.PR, author, head string) (prartifact.Artifact, bool, error) {
	page, found, err := prartifact.Read(ctx, pr, statusPage, author)
	if errors.Is(err, prartifact.ErrUnavailable) {
		return readStandIn(ctx, pr, author, head, err)
	}
	return page, found, err
}

// readStandIn reads the comment that holds the page where artifacts are
// unavailable. With no such comment, or one that only links to the page, why
// becomes a note that fails nothing.
func readStandIn(ctx context.Context, pr prartifact.PR, author, head string, why error) (page prartifact.Artifact, found bool, err error) {
	c, found, err := prartifact.ReadComment(ctx, pr, statusPage, author)
	if err != nil || !found || strings.HasPrefix(c.Body, prartifact.Moved) {
		return page, false, cmp.Or(err, checkkit.Internal(why))
	}
	page.Body = strings.TrimSuffix(strings.TrimSpace(c.Body), prartifact.Marker(statusPage))
	if strings.Contains(page.Body, head) {
		page.Commit = head
	}
	return page, true, nil
}
