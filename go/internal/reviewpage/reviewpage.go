// Package reviewpage writes and reads a pull request's review page.
//
// That artifact holds a self-review's summary and the state of each inline
// finding. The findings themselves stay review comments.
package reviewpage

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// Name is the artifact that holds a pull request's review page.
const Name = "review"

// The states a finding can have.
const (
	fixed    = "Fixed"
	answered = "Answered"
	open     = "Open"
)

// The findings come first, so a comment cut to length keeps them. They end
// where the summary starts, so no summary can add one.
const (
	findingsHead = "\n## Findings\n"
	summaryHead  = "\n## Summary\n"
)

// openItem begins the list item of an open finding.
const openItem = "- " + open + ": "

// maxQuote is how many characters of a finding its item quotes.
const maxQuote = 120

// Review is what a self-review says beside its inline findings.
type Review struct {
	// Commit is the full ID of the commit it read.
	Commit  string
	Summary string
}

// Text is the page for r on pr: each thread's finding with its state and
// link, then the summary.
func Text(pr prartifact.PR, r Review, threads []aftereffect.ReviewThread) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Reviewed commit: [`%.7s`](https://github.com/%s/commit/%s)\n%s\n", r.Commit, pr.Repo, r.Commit, findingsHead)
	if len(threads) == 0 {
		b.WriteString("No inline findings.\n")
	}
	for _, t := range threads {
		fmt.Fprintf(&b, "- %s: `%s`%s, %s\n  %s\n", state(t), t.Path, line(t), quote(t.Finding.Body), t.Finding.URL)
	}
	if summary := strings.TrimSpace(r.Summary); summary != "" {
		b.WriteString(summaryHead + "\n" + summary + "\n")
	}
	return b.String()
}

// commitLink finds the reviewed commit a page opens with.
var commitLink = regexp.MustCompile(`^Reviewed commit: \[[^\]]*\]\(\S+/commit/([0-9a-f]{40})\)`)

// Parse reads back the review a page was made from, empty for no page.
func Parse(page string) Review {
	var r Review
	if m := commitLink.FindStringSubmatch(page); m != nil {
		r.Commit = m[1]
	}
	_, r.Summary, _ = strings.Cut(page, summaryHead)
	return r
}

// line names the thread's line, or nothing for a whole file.
func line(t aftereffect.ReviewThread) string {
	if t.Line == 0 {
		return ""
	}
	return fmt.Sprintf(" line %d", t.Line)
}

// inert keeps a cut code span or an HTML comment from hiding later items.
var inert = strings.NewReplacer("`", "", "<", "&lt;")

// quote is the first line of a finding, cut to maxQuote characters.
func quote(body string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	text := []rune(strings.TrimSpace(first))
	if len(text) > maxQuote {
		text = append(text[:maxQuote:maxQuote], '…')
	}
	return inert.Replace(string(text))
}

// state names a settled finding answered when the last reply says anything
// but fixed.
func state(t aftereffect.ReviewThread) string {
	last, replied := lastReply(t)
	if !settled(t, last) {
		return open
	}
	if replied && !strings.HasPrefix(strings.ToLower(last.Body), "fixed") {
		return answered
	}
	return fixed
}

// settled reports whether t's thread is resolved, or its last reply is by
// the pull request's author.
func settled(t aftereffect.ReviewThread, last aftereffect.ThreadComment) bool {
	return t.Resolved || (last.Author != "" && last.Author == t.PullAuthor)
}

// lastReply is the newest reply. It leaves out an app's, such as
// comment-check's, unless that app opened the pull request.
func lastReply(t aftereffect.ReviewThread) (last aftereffect.ThreadComment, found bool) {
	for _, c := range t.Latest {
		if c.URL != t.Finding.URL && (!c.Bot || c.Author == t.PullAuthor) {
			last, found = c, true
		}
	}
	return last, found
}

// Open returns the link of each open finding a page lists. A page without a
// findings section, which Text never writes, is an error.
func Open(page string) ([]string, error) {
	_, rest, found := strings.Cut(page, findingsHead)
	if !found && page != "" {
		return nil, errors.New("it has no findings section")
	}
	findings, _, _ := strings.Cut(rest, summaryHead)
	var links []string
	lines := strings.Split(findings, "\n")
	for i, l := range lines[:len(lines)-1] {
		if strings.HasPrefix(l, openItem) {
			links = append(links, strings.TrimSpace(lines[i+1]))
		}
	}
	return links, nil
}

// Published returns the page author published on pr, or "" for none. Where
// GitHub refused an artifact, that is author's comment, unless it only links.
func Published(ctx context.Context, pr prartifact.PR, author string) (string, error) {
	a, found, err := prartifact.Read(ctx, pr, Name, author)
	if found || (err != nil && !errors.Is(err, prartifact.ErrUnavailable)) {
		return a.Body, err
	}
	c, _, commentErr := prartifact.ReadComment(ctx, pr, Name, author)
	if strings.HasPrefix(c.Body, prartifact.Moved) {
		return "", checkkit.Internal(err)
	}
	return strings.TrimSuffix(strings.TrimSpace(c.Body), prartifact.Marker(Name)), commentErr
}
