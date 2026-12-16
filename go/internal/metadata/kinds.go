package metadata

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/epic"
	"github.com/may-journal/fitness-runner/go/pkg/mdtemplate"
)

// kindRule is what a kind adds beyond its template's shape: body checks,
// links, and title and section rules. Its shape serves a repo without the
// kind's template.
type kindRule struct {
	checks []string
	links  func(t target, gh aftereffect.Client) []string
	fields func(t target) []string
	shape  *mdtemplate.Spec
}

// kindRules are the rules each kind label adds, so a kind with no entry needs
// only a template file.
var kindRules = map[string]kindRule{
	"Plan": {checks: []string{"plan-structure"}},
	"Epic": {checks: []string{"epic-structure"}, links: subIssueErrors},
	"ADR":  {fields: adrErrors, shape: &adrShape},
}

// planChecks are the checks a Plan body gets, for branch-check.
var planChecks = slices.Concat(kindRules["Plan"].checks, bodyChecks)

// issuePath is the virtual path of an issue body with labels. Its kind is
// the first label root's templates or kindRules name, else none.
func issuePath(root string, labels []string) string {
	kinds := discoverKinds(root)
	for _, label := range labels {
		if _, ok := kinds[label]; ok {
			return checkkit.IssueBodyPath(label)
		}
	}
	return checkkit.IssueBodyPath("")
}

// IssueBodyChecks are the checks issue-check gives a body of the kind label
// names, or nil for a label that names no kind. An unlabeled body, "", gets
// the body checks alone.
func IssueBodyChecks(label string) []string {
	if _, ok := kindRules[label]; !ok && label != "" {
		return nil
	}
	return slices.Concat(kindRules[label].checks, bodyChecks)
}

// issueKind is one kind of labeled issue: its label, its template's shape when
// no check judges that, and its rule.
type issueKind struct {
	label string
	spec  *mdtemplate.Spec
	rule  kindRule
}

// discoverKinds reads the kinds root's issue templates keyed by first label,
// leaving a template's shape to the checks a kind's rule names.
func discoverKinds(root string) map[string]issueKind {
	kinds := map[string]issueKind{}
	for label, rule := range kindRules {
		kinds[label] = issueKind{label: label, spec: rule.shape, rule: rule}
	}
	for label, template := range mdtemplate.IssueTemplates(root) {
		k := issueKind{label: label, rule: kindRules[label]}
		if len(k.rule.checks) == 0 {
			spec := mdtemplate.KindSpec(template, label)
			k.spec = &spec
		}
		kinds[label] = k
	}
	return kinds
}

// onlyKind limits discoverKinds to one label, for the plan-check alias.
func onlyKind(label string) func(root string) map[string]issueKind {
	return func(root string) map[string]issueKind {
		return map[string]issueKind{label: discoverKinds(root)[label]}
	}
}

// classify picks t's kind from its labels. An issue with no kind label does
// not apply; one with two judges by the first and reports the second.
func classify(t target, kinds map[string]issueKind) (issueKind, []string, bool) {
	var found []string
	for _, l := range t.Labels {
		if _, ok := kinds[l]; ok {
			found = append(found, l)
		}
	}
	switch len(found) {
	case 0:
		return issueKind{}, nil, false
	case 1:
		return kinds[found[0]], nil, true
	}
	return kinds[found[0]], []string{fmt.Sprintf("the issue has %d kind labels (%s); keep the one label that names its kind", len(found), strings.Join(found, ", "))}, true
}

// judge runs the kind's template shape, its checks and the doc checks on
// t's body, then its links, reporting each finding once.
func (k issueKind) judge(t target, gh aftereffect.Client, b blobChecker) []string {
	var errs []string
	if k.spec != nil {
		errs = mdtemplate.Validate(t.Body, *k.spec)
	}
	errs = append(errs, b.judge(checkkit.IssueBodyPath(k.label), slices.Concat(k.rule.checks, bodyChecks), t.Body)...)
	if k.rule.links != nil {
		errs = append(errs, k.rule.links(t, gh)...)
	}
	if k.rule.fields != nil {
		errs = append(errs, k.rule.fields(t)...)
	}
	return unique(errs)
}

// unique drops repeated findings, keeping the first of each.
func unique(errs []string) []string {
	var out []string
	for _, e := range errs {
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out
}

// issueTargets is the triggering issue with the labels its event carries,
// or every open issue with a kind label on workflow_dispatch.
func issueTargets(ev ghEvent, gh aftereffect.Client, b blobChecker) ([]target, error) {
	if ev.name == "workflow_dispatch" {
		return openOfKinds(gh, discoverKinds(b.root))
	}
	if why := idleEvent(ev, notVerdictLabel, true); why != "" {
		fmt.Println(why)
		return nil, nil
	}
	ts, err := eventTarget(ev.name, "issue", ev.Issue)
	if err != nil {
		return nil, err
	}
	if ev.Action == "closed" {
		return parentTargets(ts[0], nil, gh)
	}
	return reopenedTargets(ev, ts, gh)
}

// reopenedTargets is the event's issue, with its parent too when it reopened.
func reopenedTargets(ev ghEvent, ts []target, gh aftereffect.Client) ([]target, error) {
	if err := eventLabels(&ts[0], gh); err != nil || ev.Action != "reopened" {
		return ts, err
	}
	return parentTargets(ts[0], ts, gh)
}

// parentTargets is rest and the parent of child, whose closing or reopening
// GitHub reports on the child alone. No parent here adds nothing.
func parentTargets(child target, rest []target, gh aftereffect.Client) ([]target, error) {
	parent, ok, err := gh.ParentTarget(child.Number)
	if err != nil {
		fmt.Printf("#%d: its parent cannot be read, so no parent is checked: %v\n", child.Number, err)
		return rest, nil
	}
	if !ok {
		fmt.Printf("#%d has no parent issue in this repository, so no parent is checked.\n", child.Number)
		return rest, nil
	}
	return append(rest, parent), nil
}

// notVerdictLabel is true for any label but those issue-check keeps.
func notVerdictLabel(name string) bool { return !aftereffect.IsVerdictLabel(name) }

// idleEvent says why an issues event cannot change a verdict, or "" when it can,
// matching the reusable workflows' job-level skips. A titled command gives
// titles to checks, so a title edit can change its verdict.
func idleEvent(ev ghEvent, relevant func(label string) bool, titled bool) string {
	switch {
	case ev.Issue == nil:
		return ""
	case ev.textKept(titled):
		return fmt.Sprintf("#%d was edited without a body change, so it is not checked.", ev.Issue.Number)
	case ev.addedLabel() != "" && !relevant(ev.addedLabel()):
		return fmt.Sprintf("#%d gained the %s label, which cannot change its verdict, so it is not checked.", ev.Issue.Number, ev.addedLabel())
	}
	return ""
}

// bodyKept reports whether ev is an edit that left the body as it was.
func (ev ghEvent) bodyKept() bool { return ev.Action == "edited" && ev.Changes.Body == nil }

// textKept reports whether ev left the body as it was, and the title too
// when titled.
func (ev ghEvent) textKept(titled bool) bool {
	return ev.bodyKept() && (!titled || ev.Changes.Title == nil)
}

// addedLabel is the label a labeled event added, or "" for any other event.
func (ev ghEvent) addedLabel() string {
	if ev.Action != "labeled" || ev.Label == nil {
		return ""
	}
	return ev.Label.Name
}

// eventLabels sets t's labels from its event payload, reading them from
// GitHub only for a payload that carries none. A read that finds the issue
// gone marks it so, and it is noted and skipped, not failed.
func eventLabels(t *target, gh aftereffect.Client) error {
	if t.EventLabels != nil {
		for _, l := range t.EventLabels {
			t.Labels = append(t.Labels, l.Name)
		}
		return nil
	}
	_, labels, err := gh.Issue(t.Number)
	t.Labels, t.Gone = labels, errors.Is(err, aftereffect.ErrIssueGone)
	if t.Gone {
		return nil
	}
	return err
}

// openOfKinds lists the open issues of every kind once each, by number.
func openOfKinds(gh aftereffect.Client, kinds map[string]issueKind) ([]target, error) {
	byNumber := map[int]target{}
	for _, l := range slices.Sorted(maps.Keys(kinds)) {
		ts, err := gh.OpenLabeled(l)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			byNumber[t.Number] = t
		}
	}
	out := slices.Collect(maps.Values(byNumber))
	slices.SortFunc(out, func(a, b target) int { return a.Number - b.Number })
	return out, nil
}

// planTargets is the triggering issue, or every open Plan on
// workflow_dispatch, each judged as a Plan.
func planTargets(ev ghEvent, gh aftereffect.Client, _ blobChecker) ([]target, error) {
	var ts []target
	var err error
	if why := idleEvent(ev, func(label string) bool { return label == "Plan" }, false); why != "" {
		fmt.Println(why)
		return nil, nil
	}
	if ev.name == "workflow_dispatch" {
		ts, err = gh.OpenLabeled("Plan")
	} else {
		ts, err = eventTarget(ev.name, "issue", ev.Issue)
	}
	for i := range ts {
		ts[i].Labels = []string{"Plan"}
	}
	return ts, err
}

// subIssueErrors fails an epic whose listed issues and GitHub sub-issues
// differ, since each must be both.
func subIssueErrors(t target, gh aftereffect.Client) []string {
	subs, err := gh.SubIssues(t.Number)
	if err != nil {
		return []string{readFailure(fmt.Sprintf("cannot read the sub-issues of #%d: %v; check gh authentication and network access, then retry", t.Number, err), err)}
	}
	refs := epic.Refs(t.Body)
	return append(listedErrors(refs, subs, gh, fmt.Sprintf("%s#%d", gh.Repo(), t.Number)), unlistedErrors(refs, subs, gh.Repo())...)
}

// listedErrors names each listed reference that is not a sub-issue.
func listedErrors(refs, subs []string, gh aftereffect.Client, parent string) []string {
	var errs []string
	for _, ref := range refs {
		full := epic.Key(ref, gh.Repo())
		if !slices.ContainsFunc(subs, func(s string) bool { return epic.Key(s, "") == full }) {
			if line := notSubIssue(ref, full, gh.Repo(), gh, parent); line != "" {
				errs = append(errs, line)
			}
		}
	}
	return errs
}

// unlistedErrors names each sub-issue the list leaves out.
func unlistedErrors(refs, subs []string, repo string) []string {
	var errs []string
	for _, s := range subs {
		if !slices.ContainsFunc(refs, func(r string) bool { return epic.Key(r, repo) == epic.Key(s, repo) }) {
			errs = append(errs, fmt.Sprintf("sub-issue %s is not listed under `## %s`; list it, or remove it as a sub-issue", shortRef(s, repo), epic.Section))
		}
	}
	return errs
}

// notSubIssue is the finding for a listed non-sub-issue; another repository's
// is read for its own parent, and is info when unreadable.
func notSubIssue(ref, full, repo string, gh aftereffect.Client, parent string) string {
	n, same := sameRepoNumber(full, repo)
	if !same {
		return otherRepoFinding(ref, full, parent, gh)
	}
	if _, _, err := gh.Issue(n); err != nil {
		return readFailure(fmt.Sprintf("%s is listed but cannot be read (%v); list only issues that exist", ref, err), err)
	}
	return notSubIssueLine(ref)
}

// otherRepoFinding judges a listed issue in another repository by its own
// parent; "" means the parent is the epic.
func otherRepoFinding(ref, full, parent string, gh aftereffect.Client) string {
	got, err := gh.ParentOf(full)
	if errors.Is(err, aftereffect.ErrIssueGone) {
		return infoMark + fmt.Sprintf("%s is listed but its sub-issue link cannot be verified, since this token cannot read it (%v)", ref, err)
	}
	if err != nil {
		return readFailure(fmt.Sprintf("cannot read the parent of %s: %v; check gh authentication and network access, then retry", ref, err), err)
	}
	if strings.EqualFold(got, parent) {
		return ""
	}
	return notSubIssueLine(ref)
}

// notSubIssueLine is the finding for a listed issue that is no sub-issue.
func notSubIssueLine(ref string) string {
	return fmt.Sprintf("%s is listed but is not a sub-issue of this epic; add it as a sub-issue", ref)
}

// shortRef is a full reference as #number when it is in repo.
func shortRef(full, repo string) string {
	if _, same := sameRepoNumber(strings.ToLower(full), repo); same {
		return full[strings.LastIndex(full, "#"):]
	}
	return full
}

// sameRepoNumber is the number of a lower-case full reference in repo.
func sameRepoNumber(full, repo string) (int, bool) {
	name, num, _ := strings.Cut(full, "#")
	n, err := strconv.Atoi(num)
	return n, err == nil && strings.EqualFold(name, repo)
}
