package repocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ADRPrefix starts the older name of a decision's check folder. A folder of
// any name proves a decision when DecisionIssue finds one in its README.
const ADRPrefix = "adr-"

// decisionLine matches a line that holds one Markdown link to an issue, labelled
// as an ADR, and nothing else.
var decisionLine = regexp.MustCompile(`(?m)^[ \t]*\[[^\]\n]*\bADR\b[^\]\n]*\]\((https://github\.com/[\w.-]+/[\w.-]+/issues/\d+)\)[ \t]*$`)

// DecisionIssue is the URL of the ADR issue a check's README says it proves,
// or "". Its line reads `[ADR issue](<full URL>)`, so another link is none.
func DecisionIssue(readme string) string {
	if m := decisionLine.FindStringSubmatch(readme); m != nil {
		return m[1]
	}
	return ""
}

// Decision is the ADR issue c's README says it proves, or "".
func (c Check) Decision() string {
	if c.Readme == "" {
		return ""
	}
	text, _ := os.ReadFile(c.Readme) // Find already failed a missing README
	return DecisionIssue(string(text))
}

// superseded matches a status line that retires the decision, such as
// `Status: Superseded by ADR 0012` or a `## Status` section opening with
// Superseded.
var superseded = regexp.MustCompile(`(?im)(^[\s>*_-]*status[\s*_]*:[\s*_]*superseded\b)|(^#+\s*status\s*$\s*^[\s>*_-]*superseded\b)`)

// Retired reports whether an ADR's text says it is superseded, so it
// needs no check of its own.
func Retired(text string) bool {
	return superseded.MatchString(text)
}

// notCheck reports whether a checks subfolder is hidden, shared code, fixtures,
// or a superseded ADR, so it holds no check.
func notCheck(folder string) bool {
	name := filepath.Base(folder)
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || slices.Contains(skipped, name) || retiredADR(folder)
}

// retiredADR reports whether folder is a decision's, whose README retires it
// and that holds no program, so it is no check.
func retiredADR(folder string) bool {
	if exists(filepath.Join(folder, Program)) || hasGo(folder) {
		return false
	}
	data, _ := os.ReadFile(filepath.Join(folder, Readme)) // no README retires nothing
	return Retired(string(data)) && keepsDecision(folder, string(data))
}

// keepsDecision reports whether folder is a decision's, by its older name or
// the ADR issue its readme links.
func keepsDecision(folder, readme string) bool {
	return strings.HasPrefix(filepath.Base(folder), ADRPrefix) || DecisionIssue(readme) != ""
}
