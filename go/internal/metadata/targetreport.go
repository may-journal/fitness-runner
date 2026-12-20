package metadata

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/report"
)

// targetReport keeps issue-body diagnostics without source locations and caps the whole sweep.
type targetReport struct {
	operation, kind string
	summary         strings.Builder
	diagnostics     []string
	targets         []int
	hint            string
	output          io.Writer
}

func newTargetReport(operation, kind string) *targetReport {
	return &targetReport{operation: operation, kind: kind, output: os.Stdout}
}

// add records a target's judgment by run. Its info lines show as notices,
// and only the other lines count as findings.
func (r *targetReport) add(number int, lines []string, run *aftereffect.LastRun) {
	errs, info := splitInfo(lines)
	r.targets = append(r.targets, number)
	fmt.Fprintf(&r.summary, "### %s #%d\n\n", r.operation, number)
	if line := run.Line(); line != "" {
		r.summary.WriteString(line + ".\n\n")
	}
	r.summary.WriteString(outcome(lines, errs))
	r.summary.WriteString(aftereffect.BulletList(errs))
	r.noteInfo(info)
	for _, message := range errs {
		r.diagnostics = append(r.diagnostics, fmt.Sprintf("#%d: %s", number, message))
	}
}

// outcome is the summary line above a target's findings, or "" when they
// speak for themselves.
func outcome(lines, errs []string) string {
	switch {
	case len(lines) == 0:
		return "Passed.\n\n"
	case len(errs) == 0:
		return "Not judged: a read failed.\n\n"
	case aftereffect.NoneRan(errs):
		return "Not judged: no check could run.\n\n"
	}
	return ""
}

// noteInfo shows each info line as a notice that never fails the run.
func (r *targetReport) noteInfo(info []string) {
	if len(info) == 0 {
		return
	}
	fmt.Fprintf(&r.summary, "Info:\n\n%s", aftereffect.BulletList(info))
	if report.Enabled() {
		for _, line := range info {
			fmt.Fprintln(r.output, report.Notice(r.operation, line))
		}
	}
}

// gone notes a target that left the repository, such as an issue moved to
// another repo, as a notice rather than a finding.
func (r *targetReport) gone(number int) {
	r.note(number, fmt.Sprintf("#%d no longer exists in this repository; it was moved or deleted, so it is skipped.", number))
}

// note records a target skipped for message, as a notice rather than a
// finding.
func (r *targetReport) note(number int, message string) {
	r.targets = append(r.targets, number)
	fmt.Fprintf(&r.summary, "### %s #%d\n\n%s\n\n", r.operation, number, report.EscapeMarkdown(message))
	if report.Enabled() {
		fmt.Fprintln(r.output, report.Notice(r.operation, message))
	}
}

func (r *targetReport) links() string {
	var b strings.Builder
	for _, number := range r.targets {
		b.WriteString(targetLink(r.kind, number))
	}
	return b.String()
}

func (r *targetReport) emit() {
	report.EmitAnnotations(r.operation, r.diagnostics, false)
}

func (r *targetReport) finish() {
	fmt.Fprintf(&r.summary, "\n%d targets checked; %d findings.\n", len(r.targets), len(r.diagnostics))
	if r.hint != "" && len(r.diagnostics) > 0 {
		fmt.Fprintf(&r.summary, "\n%s\n", r.hint)
	}
	fmt.Fprint(r.output, r.summary.String())
	report.WriteSummary(r.summary.String() + r.links())
	r.emit()
}

// targetURL uses environment metadata, never temporary body-file locations.
func targetURL(kind string, number int) string {
	server := os.Getenv("GITHUB_SERVER_URL")
	if server == "" {
		server = "https://github.com"
	}
	repo := os.Getenv("GITHUB_REPOSITORY")
	if repo == "" {
		return ""
	}
	link, err := url.JoinPath(server, repo, kind, fmt.Sprint(number))
	if err != nil {
		return ""
	}
	return strings.NewReplacer("(", "%28", ")", "%29").Replace(link)
}

// targetLink is shared by successful and failed target operations.
func targetLink(kind string, number int) string {
	if link := targetURL(kind, number); link != "" {
		return fmt.Sprintf("\n[View #%d](%s)\n", number, link)
	}
	return ""
}
