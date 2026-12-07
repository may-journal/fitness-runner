// Package metadata shares GitHub judgments between local checks and Actions,
// as go/docs/github.md describes.
package metadata

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// ghCommand declares one GitHub command's targets, body checks and
// after-effect, run by runGH so a command adds no plumbing.
type ghCommand struct {
	// kind is the URL segment for target links: "issues" or "pull".
	kind    string
	targets func(ev ghEvent, gh aftereffect.Client, b blobChecker) ([]target, error)
	checks  []string
	// doc is the virtual path checks judge a target's body at; nil is an
	// issue's, by its kind label.
	doc func(t target) string
	// kinds, when set, judges each target by its issue kind instead of
	// checks: the kinds the checkout's templates and kindRules name.
	kinds func(root string) map[string]issueKind
	// titled holds each issue's title prefix and kind labels to each other,
	// by the prefixes run reads into prefixes.
	titled   bool
	prefixes map[string]string
	// links judges what a body points at, such as the issues a PR closes.
	links  func(t target, gh aftereffect.Client, b blobChecker) []string
	effect aftereffect.Effect
	// failOnFindings exits 1 when any target fails; close-check instead
	// succeeds once its effect has reopened the issue.
	failOnFindings bool
	// hint ends a run summary with findings, such as how to re-check locally.
	hint string
	// describe, when set, reports each target as a notice that never fails
	// the run, instead of by findings.
	describe func(t target) string
}

// PRBodyChecks are the checks pr-check gives a PR body, which the Claude
// Code hook also gives a draft one.
var PRBodyChecks = append([]string{"pr-structure"}, bodyChecks...)

// ghCommands are the GitHub commands, by subcommand name.
var ghCommands = map[string]ghCommand{
	"issue-check": {
		kind: "issues", targets: issueTargets, kinds: discoverKinds, titled: true,
		effect: aftereffect.IssueVerdict, failOnFindings: true,
	},
	// plan-check is issue-check for Plan issues only, for repos whose
	// workflow still calls it.
	"plan-check": {
		kind: "issues", targets: planTargets, kinds: onlyKind("Plan"),
		effect: aftereffect.IssueVerdict, failOnFindings: true,
	},
	"pr-check": {
		kind: "pull", targets: prTargets,
		checks: PRBodyChecks, doc: at(checkkit.PullBodyPath),
		links: prLinks, failOnFindings: true,
	},
	"close-check": {
		kind: "issues", targets: closeTargets,
		checks: []string{"issue-checklist"},
		effect: aftereffect.SettleClose,
	},
	"comment-check": {
		kind: "issues", targets: commentTargets,
		checks: CommentChecks, doc: at(checkkit.CommentBodyPath),
		effect: aftereffect.CommentReply, failOnFindings: true,
		hint: aftereffect.RecheckHint,
	},
	"dupe-check": {
		kind: "issues", targets: dupeTargets,
		effect: aftereffect.DupeComment, describe: describeDupes,
	},
}

// RunGH runs the named GitHub command against the Actions event.
func RunGH(name string) int {
	root, err := os.Getwd()
	if err != nil {
		return ghFailure(name, err)
	}
	ev, err := readEvent()
	if err != nil {
		return ghFailure(name, err)
	}
	gh, err := aftereffect.NewClient()
	if err != nil {
		return ghFailure(name, err)
	}
	return ghCommands[name].run(name, ev, gh, blobChecker{root})
}

// run judges each target, applies the effect, and reports the sweep.
func (c ghCommand) run(name string, ev ghEvent, gh aftereffect.Client, b blobChecker) int {
	kinds := c.kindsAt(b.root)
	prefixes, titleErr := c.titlesAt(b.root, kinds)
	c.prefixes = prefixes
	targets, err := c.targets(ev, gh, b)
	if err = cmp.Or(err, titleErr); err != nil {
		return ghFailure(name, err)
	}
	rep := newTargetReport(name, c.kind)
	rep.hint = c.hint
	failed := false
	for _, t := range targets {
		bad, err := c.check(gh, b, rep, t, kinds)
		failed = failed || bad
		if err != nil {
			rep.finish()
			return ghFailure(fmt.Sprintf("%s #%d", name, t.Number), err)
		}
	}
	rep.finish()
	return c.exitCode(name, failed)
}

// titlesAt is the title prefix of each kind label at root, or none when
// the command does not hold titles to labels.
func (c ghCommand) titlesAt(root string, kinds map[string]issueKind) (map[string]string, error) {
	if !c.titled {
		return nil, nil
	}
	return kindTitles(root, kinds)
}

// kindsAt is the issue kinds the checkout at root names, or none when the
// command does not judge kinds.
func (c ghCommand) kindsAt(root string) map[string]issueKind {
	if c.kinds == nil {
		return nil
	}
	return c.kinds(root)
}

// check judges one target, reacts, and reports whether it failed, only noting a
// target that left the repository or lacks a kind label.
func (c ghCommand) check(gh aftereffect.Client, b blobChecker, rep *targetReport, t target, kinds map[string]issueKind) (bool, error) {
	if t.Gone {
		rep.gone(t.Number)
		return false, nil
	}
	t, found, skip := c.findings(gh, b, t, kinds)
	if skip != "" {
		rep.note(t.Number, skip)
		return false, nil
	}
	errs, _ := splitInfo(found)
	err := c.reactUnlessInfo(gh, t, found, errs)
	if errors.Is(err, aftereffect.ErrIssueGone) {
		rep.gone(t.Number)
		return false, nil
	}
	if c.describe != nil {
		rep.note(t.Number, c.describe(t))
		return false, err
	}
	rep.add(t.Number, found)
	return len(errs) > 0, err
}

// reactUnlessInfo reacts to a judgment, except one with only info lines,
// which never judged the target and so must leave its state alone.
func (c ghCommand) reactUnlessInfo(gh aftereffect.Client, t target, found, errs []string) error {
	if len(errs) == 0 && len(found) > 0 {
		return nil
	}
	return c.react(gh, t, errs)
}

// findings judges t by the declared checks, or by its issue kind when the
// command judges kinds, returning t with its kind set. skip says why an
// issue with no kind label is not checked.
func (c ghCommand) findings(gh aftereffect.Client, b blobChecker, t target, kinds map[string]issueKind) (target, []string, string) {
	if c.kinds == nil {
		return t, c.judge(t, gh, b), ""
	}
	k, labelErrs, ok := classify(t, kinds)
	titleErrs, named := titleErrors(t, c.prefixes)
	if !ok && len(titleErrs) == 0 {
		return t, nil, fmt.Sprintf("#%d has no issue kind label, so it is not checked.", t.Number)
	}
	if !ok {
		t.Kind = named
		return t, titleErrs, ""
	}
	t.Kind = k.label
	return t, slices.Concat(labelErrs, titleErrs, k.judge(t, gh, b)), ""
}

// judge runs the declared checks on the target's body and its links.
func (c ghCommand) judge(t target, gh aftereffect.Client, b blobChecker) []string {
	errs := b.judge(c.docOf(b.root, t), c.checks, t.Body)
	if c.links != nil {
		errs = append(errs, c.links(t, gh, b)...)
	}
	return errs
}

// docOf is the virtual path c's checks judge t's body at.
func (c ghCommand) docOf(root string, t target) string {
	if c.doc == nil {
		return issuePath(root, t.Labels)
	}
	return c.doc(t)
}

// at is the doc function of a command whose bodies all share path doc.
func at(doc string) func(target) string {
	return func(target) string { return doc }
}

// react applies the declared after-effect, if any.
func (c ghCommand) react(gh aftereffect.Client, t target, errs []string) error {
	if c.effect == nil {
		return nil
	}
	return c.effect(gh, t, errs)
}

// exitCode is 1 when a target failed and the command fails on findings.
func (c ghCommand) exitCode(name string, failed bool) int {
	if failed && c.failOnFindings {
		fmt.Fprintf(os.Stderr, "fitness %s: one or more targets have violations.\n", name)
		return 1
	}
	return 0
}

// ghFailure reports an error that stopped a GitHub command.
func ghFailure(name string, err error) int {
	if checkkit.IsInternal(err) {
		report.Info("fitness "+name, err)
		return 0
	}
	report.Error("fitness "+name, err)
	return 1
}

// prTargets is the triggering PR, or every open PR on workflow_dispatch.
func prTargets(ev ghEvent, gh aftereffect.Client, _ blobChecker) ([]target, error) {
	if ev.name == "workflow_dispatch" {
		return gh.OpenPRs()
	}
	if ev.PullRequest == nil {
		return eventTarget(ev.name, "pull_request", nil)
	}
	t, err := livePR(*ev.PullRequest, gh)
	return []target{t}, err
}

// livePR is the event's PR with the title and body GitHub holds now, since
// "Re-run job" replays the payload's snapshot of them. When GitHub cannot be
// reached, it keeps the payload's, with a warning.
func livePR(t target, gh aftereffect.Client) (target, error) {
	now, err := gh.PR(t.Number)
	if checkkit.IsInternal(err) {
		fmt.Fprintf(os.Stderr, "fitness pr-check: cannot reach GitHub for PR #%d, so it judges the title and body the event carries: %v\n", t.Number, err)
		return t, nil
	}
	if err != nil {
		return t, fmt.Errorf("read PR #%d: %w", t.Number, err)
	}
	t.Title, t.Body = now.Title, now.Body
	return t, nil
}

// eventTarget is the one target an event carries.
func eventTarget(event, field string, t *target) ([]target, error) {
	if t == nil {
		return nil, fmt.Errorf("no %s in the %q event", field, event)
	}
	return []target{*t}, nil
}

// closeTargets is the issue an `issues: closed` event carries, unless it was
// closed as dropped work, where unfinished items are expected.
func closeTargets(ev ghEvent, _ aftereffect.Client, _ blobChecker) ([]target, error) {
	if ev.Issue == nil || ev.Action != "closed" {
		return nil, fmt.Errorf("no closed issue in the %q event", ev.name)
	}
	t := *ev.Issue
	if t.StateReason == "not_planned" || t.StateReason == "duplicate" {
		fmt.Printf("#%d closed as %s; unfinished items are allowed.\n", t.Number, t.StateReason)
		return nil, nil
	}
	t.ClosedBy = ev.Sender.Login
	return []target{t}, nil
}

// ghEvent is the part of the Actions event payload the GitHub commands read.
type ghEvent struct {
	name        string
	Action      string        `json:"action"`
	PullRequest *target       `json:"pull_request"`
	Issue       *target       `json:"issue"`
	Comment     *eventComment `json:"comment"`
	// Review is the review a pull_request_review event submitted; its
	// inline comments are read by its id.
	Review *struct {
		ID int64 `json:"id"`
	} `json:"review"`
	// Changes names the fields an edit changed; Body or Title is nil when
	// that field stayed as it was.
	Changes struct {
		Body  *struct{} `json:"body"`
		Title *struct{} `json:"title"`
	} `json:"changes"`
	// Label is the label a labeled event added.
	Label *struct {
		Name string `json:"name"`
	} `json:"label"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
}

// readEvent loads the triggering event from the Actions environment.
func readEvent() (ghEvent, error) {
	ev := ghEvent{name: os.Getenv("GITHUB_EVENT_NAME")}
	data, err := os.ReadFile(os.Getenv("GITHUB_EVENT_PATH"))
	if err != nil {
		return ev, checkkit.Internal(fmt.Errorf("read the event payload: %w", err))
	}
	if err := json.Unmarshal(data, &ev); err != nil {
		return ev, fmt.Errorf("read the event payload: %w", err)
	}
	return ev, nil
}
