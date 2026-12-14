// Package adr finds architecture decision records kept as files and reads
// their parts. adr-as-issue fails such files, and `fitness adr-migrate` moves
// each into an `ADR` issue.
package adr

import (
	"path"
	"regexp"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/mdtemplate"
	"github.com/may-journal/fitness-runner/go/pkg/mdx"
)

// Why a file is an ADR, as each rule names it.
const (
	RuleFolder   = "a Markdown file in an `adr` folder is an ADR"
	RuleTitle    = "a title starting with ADR makes the file an ADR"
	RuleSections = "`## Context`, `## Decision` and `## Consequences` sections make the file an ADR"
)

// DecisionSections are the parts of an ADR file that state its decision, in
// order.
var DecisionSections = []string{"Context", "Decision", "Consequences"}

// IssueSections are an `ADR` issue's headings, in order, each holding the
// file section at the same place in DecisionSections.
var IssueSections = []string{"Background", "Decision", "Currently Known Consequences"}

// IssueHeadings are the headings root's `ADR` issue template gives, so a
// migrated issue passes issue-check there. A repo without such a template,
// or one whose sections do not match the file's in number, gets
// IssueSections.
func IssueHeadings(root string) []string {
	template, ok := mdtemplate.IssueTemplates(root)[Label]
	if !ok {
		return IssueSections
	}
	var out []string
	for _, h := range mdx.Headings(template) {
		if h.Level == 2 {
			out = append(out, h.Text)
		}
	}
	if len(out) != len(DecisionSections) {
		return IssueSections
	}
	return out
}

// issueURL matches one full GitHub issue URL.
var issueURL = regexp.MustCompile(`https://github\.com/[\w.-]+/[\w.-]+/issues/\d+`)

// pointer matches a text that is one full GitHub issue URL and nothing else.
var pointer = regexp.MustCompile(`^` + issueURL.String() + `$`)

// titleADR matches a top-level heading that starts with the word ADR.
var titleADR = regexp.MustCompile(`^ADR(?:[\s:]|-\d)`)

// IsPointer reports whether content is only a full issue URL, the text an
// ADR file keeps once its decision moved into that issue.
func IsPointer(content string) bool {
	return pointer.MatchString(strings.TrimSpace(content))
}

// issueLine matches a line that holds one full issue URL and nothing else,
// bare or as the target of one Markdown link.
var issueLine = regexp.MustCompile(`(?m)^[ \t]*(?:(` + issueURL.String() + `)|\[[^\]\n]*\]\((` + issueURL.String() + `)\))[ \t]*$`)

// LinkedIssue is the ADR issue URL a check README keeps alone on a line,
// bare or as one Markdown link, or "". A URL inside a sentence is none.
func LinkedIssue(content string) string {
	if m := issueLine.FindStringSubmatch(content); m != nil {
		return m[1] + m[2]
	}
	return ""
}

// FirstIssueURL is the first full issue URL in text, or "".
func FirstIssueURL(text string) string {
	return issueURL.FindString(text)
}

// Rule says which rule makes rel, holding content, an ADR file. Only
// Markdown outside `.github/`, where the issue template lives, counts, and a
// pointer to the issue is no ADR.
func Rule(rel, content string) (string, bool) {
	switch {
	case !candidate(rel, content):
		return "", false
	case inADRFolder(rel):
		return RuleFolder, true
	case titledADR(content):
		return RuleTitle, true
	case hasDecision(content):
		return RuleSections, true
	}
	return "", false
}

// candidate reports whether rel may be an ADR file: Markdown outside
// `.github/` that is no pointer to an issue.
func candidate(rel, content string) bool {
	return MayBe(rel) && !IsPointer(content)
}

// MayBe reports whether rel's path lets it be an ADR file. Only Markdown
// outside `.github/` that is no template can be one.
func MayBe(rel string) bool {
	return mdx.IsMarkdown(strings.ToLower(rel)) && !strings.HasPrefix(rel, ".github/") && !mdtemplate.IsTemplate(rel)
}

// inADRFolder reports whether a folder of rel is named `adr`. The folder's
// README or index is not one.
func inADRFolder(rel string) bool {
	if listsADRs(strings.ToLower(path.Base(rel))) {
		return false
	}
	dirs := strings.Split(rel, "/")
	for _, dir := range dirs[:len(dirs)-1] {
		if strings.EqualFold(dir, "adr") {
			return true
		}
	}
	return false
}

// listsADRs reports whether a lowercased file name in an `adr` folder names
// its README or index.
func listsADRs(name string) bool {
	return name == "readme.md" || name == "index.md"
}

// titledADR reports whether content's first top-level heading starts with
// the word ADR.
func titledADR(content string) bool {
	return titleADR.MatchString(Title(content))
}

// hasDecision reports whether content holds every decision section.
func hasDecision(content string) bool {
	for _, s := range DecisionSections {
		if _, ok := mdtemplate.SectionText(content, s); !ok {
			return false
		}
	}
	return true
}

// Title is the text of content's first top-level heading, or "".
func Title(content string) string {
	for _, h := range mdx.Headings(content) {
		if h.Level == 1 {
			return h.Text
		}
	}
	return ""
}
