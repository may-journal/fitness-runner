package main

import (
	"fmt"
	"regexp"
	"strings"
)

// lagNote ends each status, since GitHub starts no workflow when a thread is
// resolved, a base branch moves or a stack changes.
const lagNote = "Updated at the last push, review or check."

// unknown stands for what GitHub has not answered.
const unknown = "unknown"

// text is the whole status. It holds no time and sorts every list, so one
// state of the PR always reads the same.
func (s status) text() string {
	lines := []string{s.headline()}
	if s.State == "OPEN" {
		lines = append(lines,
			"Checks: "+s.checks.text(),
			"Review threads: "+s.threads.text(),
			"Conflicts: "+s.conflicts(),
			"Waiting on: "+s.waiting())
	}
	// Two spaces end a line in Markdown, on the page and in the comment.
	return strings.Join(append(lines, lagNote), "  \n")
}

// headline is the PR's state and its head commit.
func (s status) headline() string {
	return fmt.Sprintf("%s · commit [`%.7s`](https://github.com/%s/commit/%s)", s.stateName(), s.HeadRefOid, env("GITHUB_REPOSITORY"), s.HeadRefOid)
}

// stateName is where the PR stands in one or two words.
func (s status) stateName() string {
	switch {
	case s.State == "MERGED":
		return "Merged"
	case s.State == "CLOSED":
		return "Closed"
	case s.IsDraft:
		return "Draft"
	case s.ReviewDecision == "APPROVED":
		return "Approved"
	}
	return "Ready for review"
}

// none reports whether no check has reported yet, as just after a push.
func (c checkCount) none() bool { return c.passed+c.running+c.cancelled+len(c.failed) == 0 }

// text counts the checks and links each that failed.
func (c checkCount) text() string {
	if c.none() {
		return "none yet"
	}
	text := fmt.Sprintf("%d passed, %d failed", c.passed, len(c.failed))
	for _, part := range []struct {
		n    int
		what string
	}{{c.running, "running"}, {c.cancelled, "cancelled"}} {
		if part.n > 0 {
			text += fmt.Sprintf(", %d %s", part.n, part.what)
		}
	}
	if len(c.failed) > 0 {
		text += ": " + failedLinks(c.failed)
	}
	return text
}

// maxFailed is how many failed checks the status names.
const maxFailed = 10

// failedLinks names the failed checks, each linked to its page.
func failedLinks(failed []check) string {
	var links []string
	for _, c := range failed[:min(len(failed), maxFailed)] {
		links = append(links, checkLink(c))
	}
	if more := len(failed) - maxFailed; more > 0 {
		links = append(links, fmt.Sprintf("and %d more", more))
	}
	return strings.Join(links, ", ")
}

// plainLink matches a link that cannot end its Markdown target early.
var plainLink = regexp.MustCompile(`^https://[\w.~:/?#@!$&*+,;=%-]+$`)

// checkLink is a check's name, linked to its page. A PR can name a check, so
// the name shows as code and any other link is dropped.
func checkLink(c check) string {
	if !plainLink.MatchString(c.DetailsURL) {
		return code(c.title())
	}
	return "[" + code(c.title()) + "](" + c.DetailsURL + ")"
}

// code shows text from a PR as code, where no Markdown, mention or link works.
func code(text string) string {
	text = strings.Join(strings.Fields(strings.ReplaceAll(text, "`", "'")), " ")
	if runes := []rune(text); len(runes) > 80 {
		text = string(runes[:80]) + "…"
	}
	return "`" + text + "`"
}

// text counts the resolved threads.
func (t threadCount) text() string {
	switch {
	case !t.known:
		return unknown
	case t.total == 0:
		return "none"
	}
	return fmt.Sprintf("%d of %d resolved", t.solved, t.total)
}

// conflicts says whether the PR conflicts with its base.
func (s status) conflicts() string {
	switch s.Mergeable {
	case "MERGEABLE":
		return "none"
	case "CONFLICTING":
		return "with " + code(s.BaseRefName)
	}
	return unknown
}

// waiting lists all that keeps the PR from merging, in one fixed order.
func (s status) waiting() string {
	var waits []string
	for _, w := range []struct {
		holds bool
		what  string
	}{
		{s.IsDraft, "the author, who has it in draft"},
		{len(s.checks.failed) > 0, "the failed checks"},
		{s.checks.cancelled > 0, "a rerun of the cancelled checks"},
		{s.checks.running > 0, "the running checks"},
		{s.checks.none(), "the checks to start"},
		{s.Mergeable == "CONFLICTING", "a fix for the conflicts"},
		{s.threads.solved < s.threads.total, "the open review threads"},
		{s.ReviewDecision == "CHANGES_REQUESTED", "the requested changes"},
		{s.ReviewDecision == "REVIEW_REQUIRED" && !s.IsDraft, "your approval"},
		{len(s.stack.others) > 0, "the rest of its stack, " + s.stack.links()},
	} {
		if w.holds {
			waits = append(waits, w.what)
		}
	}
	if len(waits) > 0 {
		return strings.Join(waits, "; ")
	}
	return s.nothing()
}

// nothing is what the PR waits on when no known state holds it back.
func (s status) nothing() string {
	if s.conflicts() == unknown || !s.threads.known || !s.stack.known {
		return unknown
	}
	return "nothing"
}

// links names each other PR of the stack.
func (p stackPeers) links() string {
	var links []string
	for _, n := range p.others {
		links = append(links, fmt.Sprintf("[#%s](https://github.com/%s/pull/%s)", n, env("GITHUB_REPOSITORY"), n))
	}
	return strings.Join(links, ", ")
}
