package aftereffect

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/report"
)

// IssueVerdict comments an issue's verdict once per body version under its
// kind's marker. It labels the Issue fitness-valid or fitness-invalid unless
// no check could run; a target with no kind is a Plan.
func IssueVerdict(gh Client, t Target, errs []string) error {
	if err := postVerdict(gh, t, errs); err != nil || NoneRan(errs) {
		return err
	}
	return labelVerdict(gh, t.Number, len(errs) == 0)
}

// kindOf is the target's kind label, Plan when none is set.
func kindOf(t Target) string {
	if t.Kind == "" {
		return planKind
	}
	return t.Kind
}

// planKind is the kind plan-check judges, and whose earlier verdicts carry
// the legacy plan-structure marker.
const planKind = "Plan"

// postVerdict keeps one live verdict per body version. A pass after a pass is
// edited in place, anything else posts anew, and older verdicts are hidden.
func postVerdict(gh Client, t Target, errs []string) error {
	kind := kindOf(t)
	prior, err := gh.Verdicts(t.Number, kind)
	if err != nil {
		return err
	}
	keep, err := liveVerdict(gh, t, errs, markers(kind, t.Body), prior)
	if err != nil {
		return err
	}
	return hideOlder(gh, prior, keep)
}

// liveVerdict returns the index of this body version's verdict, or -1 for a
// new comment. The same verdict, or a pass after a pass, is rewritten in
// place so its last-run line stays current.
func liveVerdict(gh Client, t Target, errs, marks []string, prior []Verdict) (int, error) {
	body := verdictComment(kindOf(t), errs, t.Run, marks[0])
	i := rewritable(prior, marks, errs)
	switch {
	case i < 0:
		return -1, gh.Comment(t.Number, body)
	case prior[i].Body == body:
		return i, nil
	}
	return i, gh.EditComment(prior[i].ID, body)
}

// rewritable is the verdict to rewrite in place, or -1: this body version's
// saying errs, else the newest one when both pass.
func rewritable(prior []Verdict, marks, errs []string) int {
	if i := sameVerdict(prior, marks, errs); i >= 0 {
		return i
	}
	last := len(prior) - 1
	if len(errs) == 0 && last >= 0 && strings.HasPrefix(prior[last].Body, passIcon) {
		return last
	}
	return -1
}

// sameVerdict is the newest verdict on this body version when it says what
// errs say, or -1. A title edit can change the verdict of one body.
func sameVerdict(prior []Verdict, marks, errs []string) int {
	i := indexOfMarker(prior, marks)
	if i < 0 || !says(prior[i].Body, errs) {
		return -1
	}
	return i
}

// says reports whether a verdict comment says errs: a pass for none, else
// a failure listing each one.
func says(comment string, errs []string) bool {
	passed := strings.HasPrefix(comment, passIcon)
	if len(errs) == 0 || passed {
		return passed == (len(errs) == 0)
	}
	return strings.Contains(comment, BulletList(errs))
}

// indexOfMarker is the newest verdict already judging this body version,
// or -1.
func indexOfMarker(prior []Verdict, marks []string) int {
	for i := len(prior) - 1; i >= 0; i-- {
		for _, mark := range marks {
			if strings.Contains(prior[i].Body, mark) {
				return i
			}
		}
	}
	return -1
}

// hideOlder hides every verdict but the live one, skipping those already
// hidden.
func hideOlder(gh Client, prior []Verdict, keep int) error {
	for i, v := range prior {
		if i == keep || v.IsHidden {
			continue
		}
		if err := gh.HideComment(v.NodeID); err != nil {
			return err
		}
	}
	return nil
}

// Labels issue-check keeps on each checked Issue.
const (
	fitnessLabel = "fitness"
	validLabel   = "fitness-valid"
	invalidLabel = "fitness-invalid"
)

// IsVerdictLabel reports whether name is a label issue-check keeps, which
// says what the verdict is and so cannot change it.
func IsVerdictLabel(name string) bool {
	_, ok := labelColors[name]
	return ok
}

// labelColors are the colors a missing label is created with.
var labelColors = map[string]string{fitnessLabel: "5319e7", validLabel: "0e8a16", invalidLabel: "d93f0b"}

// labelVerdict adds the fitness label and the label matching the verdict,
// and removes the opposite verdict label.
func labelVerdict(gh Client, n int, valid bool) error {
	want, drop := validLabel, invalidLabel
	if !valid {
		want, drop = invalidLabel, validLabel
	}
	_, labels, err := gh.Issue(n)
	if err != nil {
		return err
	}
	if err := addMissing(gh, n, labels, []string{fitnessLabel, want}); err != nil {
		return err
	}
	if HasLabel(labels, drop) {
		return gh.RemoveLabel(n, drop)
	}
	return nil
}

// addMissing adds the wanted labels the Issue lacks, creating each in the
// repo first when it does not exist.
func addMissing(gh Client, n int, labels, want []string) error {
	var add []string
	for _, l := range want {
		if HasLabel(labels, l) {
			continue
		}
		if err := gh.EnsureLabel(l, labelColors[l]); err != nil {
			return err
		}
		add = append(add, l)
	}
	if len(add) == 0 {
		return nil
	}
	return gh.AddLabels(n, add)
}

// HasLabel reports whether labels contains name exactly.
func HasLabel(labels []string, name string) bool {
	for _, l := range labels {
		if l == name {
			return true
		}
	}
	return false
}

// MarkerPrefixes are the comment-marker prefixes that name a kind's
// verdicts, including the earlier `fitness:plan-structure:` for Plan so
// older verdicts still count.
func MarkerPrefixes(kind string) []string {
	prefixes := []string{"fitness:issue-check:" + KindID(kind) + ":"}
	if kind == planKind {
		prefixes = append(prefixes, "fitness:plan-structure:")
	}
	return prefixes
}

// KindID is a kind label as it appears in markers: lower case, with each
// run of spaces a hyphen.
func KindID(kind string) string {
	return strings.Join(strings.Fields(strings.ToLower(kind)), "-")
}

// markers tag a comment with a hash of the body it judged, one per prefix, led
// by the one new verdicts carry.
func markers(kind, body string) []string {
	hash := shortHash(body)
	var marks []string
	for _, p := range MarkerPrefixes(kind) {
		marks = append(marks, "<!-- "+p+hash+" -->")
	}
	return marks
}

// shortHash is the first 12 hex digits of text's SHA-256, which every
// marker uses to name the text it judged.
func shortHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:12]
}

// passIcon starts every passing verdict.
const passIcon = "✅"

// verdictComment is the verdict comment for an issue body of kind, judged by
// run. It keeps errs whole as one list, which says matches, and names the
// kind whether it is new or rewritten.
func verdictComment(kind string, errs []string, run *LastRun, mark string) string {
	head := "❌ " + kind + " needs work:\n"
	switch {
	case len(errs) == 0:
		return passIcon + " " + kind + " looks good." + footer(run, mark)
	case NoneRan(errs):
		head = "⚠️ The " + kind + " checks could not run, so they did not judge it. Nothing found it breaking a rule:\n"
	}
	return head + strings.TrimSuffix(BulletList(errs), "\n") + footer(run, mark)
}

// footer ends a verdict with its last run, its attribution and the
// body-version marker; a nil run leaves out the last run.
func footer(run *LastRun, mark string) string {
	return "\n\n" + attribution(run) + "\n\n" + mark
}

// BulletList renders errs as a markdown list.
func BulletList(errs []string) string {
	var b strings.Builder
	for _, e := range errs {
		b.WriteString("- " + report.EscapeMarkdown(e) + "\n")
	}
	return b.String()
}
