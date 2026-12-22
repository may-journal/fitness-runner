package metadata

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/mdx"
)

// pageChecks judge a status page as a comment, and refuse open questions.
var pageChecks = append(slices.Clone(CommentChecks), "open-questions")

// The text a status page may not hold. That is a short issue or PR reference,
// a link target, which must be a full URL, and a sentence that asks.
var (
	bareRef    = regexp.MustCompile(`(?:^|[\s(,])((?:[\w.-]+/[\w.-]+)?#\d+)\b`)
	linkTarget = regexp.MustCompile(`\]\(([^)\s]+)`)
	asks       = regexp.MustCompile(`\?["')\]]*(?:\s|\||$)`)
)

// pageText judges a status page's words by the comment rules, and by the
// rules for links and questions that only a page has.
func (b blobChecker) pageText(body string) []string {
	b.extra, body = nil, ownText(body)
	errs := slices.Concat(b.judge(checkkit.CommentBodyPath, pageChecks, body), linkErrors(body), questionErrors(body))
	for i, e := range errs {
		errs[i] = "status page: " + e
	}
	return errs
}

// published matches what `fitness status publish` opens a page with, then what
// it opens the comment beside the page with.
var published = regexp.MustCompile(`^(?:\| Head commit \| Agent \|.*(?:\n\|.*)*\n\n|Status by .*\n\n## Status\n\n)`)

// ownText is body without the opening `fitness status publish` adds. Findings
// then name the lines of the file the agent wrote.
func ownText(body string) string { return published.ReplaceAllString(body, "") }

// linkErrors refuses each short reference and each link target that is no full
// URL.
func linkErrors(body string) []string {
	text := mdx.StripCode(body)
	var errs []string
	for _, m := range bareRef.FindAllStringSubmatch(text, -1) {
		errs = append(errs, fmt.Sprintf("%q is a short reference; write its full https:// link", m[1]))
	}
	for _, m := range linkTarget.FindAllStringSubmatch(text, -1) {
		if !strings.HasPrefix(m[1], "https://") {
			errs = append(errs, fmt.Sprintf("the link target %q is no full link; start it with https://", m[1]))
		}
	}
	return errs
}

// questionErrors refuses each line that asks something, since a page notifies
// nobody and takes no reply.
func questionErrors(body string) []string {
	var errs []string
	for i, line := range strings.Split(mdx.StripCode(body), "\n") {
		if asks.MatchString(line) {
			errs = append(errs, fmt.Sprintf("line %d asks a question, and nobody can answer a page; ask it in chat", i+1))
		}
	}
	return errs
}
