// Package metadata shares GitHub judgments between local checks and Actions.
//
// An Issue's or PR's body is no file, so the file runner never sees it. These
// commands run its checks on an Actions event, so labeled kinds meet the
// same rules locally and on GitHub.
//
// # issue-check
//
// Each .github/ISSUE_TEMPLATE/*.md in the checkout is a kind, keyed by its
// labels front matter. Its headings and pitch give the sections the body
// needs. A Plan also gets plan-structure, and an Epic gets epic-structure
// plus a match against its GitHub sub-issues. Any other kind needs only its
// template.
//
// An issue with no kind label passes, and one with two fails. The command
// keeps one verdict comment and label per kind and body version. It hides
// older verdicts and fails the run when any judged issue has violations.
// Only the bot's own comments count, so a pasted marker never does.
//
// A workflow_dispatch run sweeps every open issue with a kind label. It
// judges each body version not seen before.
//
// # pr-check
//
// A PR has a status check, so pr-check writes no comment. It judges the
// title and body, and reads each closed issue's checklist. It writes
// violations to the run summary and fails the run, so the red check blocks
// the merge. A workflow_dispatch run sweeps every open PR.
//
// An agent's PR also needs its status page, the one `fitness status publish`
// keeps, to name the head commit. A push leaves that page out of date, so the
// run fails until the agent publishes again, which reruns it. A PR by a person,
// by the org's automation, or opened before the release that carries this check
// needs no page.
//
// In a private repo, a PR whose body or comments embed an image that anyone
// can open fails. GitHub attachments, files in a private repo and badges pass.
//
// The same PRs fail while their review page lists an open finding, once opened
// after the release that carries that check.
// Fix or answer the finding, then run `fitness review publish <PR>`, which
// also reruns the check.
//
// Never close and reopen a PR to rerun one check, since that reruns every
// workflow. In other repos pr-check runs from this repo's workflow, so
// `gh run rerun` gets a 404 there. Call the rerun endpoint directly instead:
//
//	gh api -X POST repos/<owner>/<repo>/actions/runs/<run-id>/rerun
//
// A rerun replays the original event, PR body included. To judge an edited
// body, push a commit.
//
// # close-check
//
// An issues closed event reopens an issue closed with unchecked items, from
// a person or a PR keyword alike. A close as not planned or as a duplicate
// skips. The comment lists the items and mentions the closer, the PR author
// and the merger. may-journal/.github syncs this caller into each repo:
//
//	on:
//	  issues:
//	    types: [closed]
//	jobs:
//	  close-check:
//	    uses: may-journal/fitness-runner/.github/workflows/close-check-reusable.yml@v1
//	    permissions:
//	      contents: read
//	      issues: write
//	      pull-requests: read
//
// # dupe-check
//
// When an issue opens or changes, dupe-check scores it against the other
// issues and notes the ones it resembles. A manual run prints every pair's
// score and writes nothing, to tune the dupeCheck scores first.
//
// The close tier acts only on open, when closeScore is above 0. close-check
// leaves an issue closed as a duplicate alone.
//
// # comment-check
//
// It judges each new or edited issue, PR and review comment by every author
// but the known bots. A submitted review is judged in one run, replying in
// each failing thread. A comment that always passed gets no reply.
//
// An agent's claim, progress or ready note on a PR fails, since the PR's
// status page holds it. An agent writes as one account, json-claude-bot. A
// review comment, an answer to a person and a finding never fail for this. The
// comment `fitness status publish` keeps beside the page is never judged.
//
// A new comment on a private repo's PR also fails for an image that anyone can
// open, since no comment starts pr-check.
//
// may-journal/.github syncs this caller into each repo:
//
//	on:
//	  issue_comment:
//	    types: [created, edited]
//	  pull_request_review:
//	    types: [submitted]
//	  pull_request_review_comment:
//	    types: [edited]
//	  workflow_dispatch:
//	jobs:
//	  comment-check:
//	    uses: may-journal/fitness-runner/.github/workflows/comment-check-reusable.yml@v1
//	    permissions:
//	      contents: read
//	      issues: write
//	      pull-requests: write
//
// Before posting, an agent runs `fitness comment-check --blob -` with the
// draft on stdin, or `--blob "<text>"`. That prints each violation with its
// line and exits 1 on any. The reply and the run summary point there too.
package metadata

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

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
	// titled gives each issue's title and labels to the checks that declare
	// the issue target, which run reads into targetChecks.
	titled       bool
	targetChecks []string
	// links judges what a body points at, such as the issues a PR closes.
	links func(t target, gh aftereffect.Client, b blobChecker) []string
	// args gives some checks more arguments for target t, by check name.
	args   func(t target, gh aftereffect.Client) map[string][]string
	effect aftereffect.Effect
	// failOnFindings exits 1 when any target fails; close-check instead
	// succeeds once its effect has reopened the issue.
	failOnFindings bool
	// hint ends a run summary with findings, such as how to re-check locally.
	hint string
	// describe, when set, reports each target as a notice that never fails
	// the run, instead of by findings.
	describe func(t target) string
	// trigger names what started the run judging a target, and sweep marks
	// a run by hand, as the event sets them.
	trigger func(t target) string
	sweep   bool
}

// PRBodyChecks are the checks pr-check gives a PR body, which the Claude
// Code hook also gives a draft one.
var PRBodyChecks = append([]string{"pr-structure", "pr-native-stack"}, bodyChecks...)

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
		links: prJudgments, args: prArgs, failOnFindings: true,
	},
	"close-check": {
		kind: "issues", targets: closeTargets,
		checks: []string{"issue-checklist"},
		effect: aftereffect.SettleClose,
	},
	"comment-check": {
		kind: "issues", targets: commentTargets,
		checks: CommentChecks, doc: at(checkkit.CommentBodyPath), links: commentJudgments,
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
	return ghCommands[name].run(name, ev, gh, blobChecker{root: root})
}

// run judges each target, applies the effect, and reports the sweep.
func (c ghCommand) run(name string, ev ghEvent, gh aftereffect.Client, b blobChecker) int {
	targets, err := c.targets(ev, gh, b)
	c.targetChecks, err = c.targetChecksAt(len(targets), err)
	if err != nil {
		return ghFailure(name, err)
	}
	kinds := c.kindsAt(b.root)
	c.trigger, c.sweep = ev.trigger, ev.name == "workflow_dispatch"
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
	b.judged = new(atomic.Int64)
	t, found, skip := c.findings(gh, b, t, kinds)
	if skip != "" {
		rep.note(t.Number, skip)
		return false, nil
	}
	t.Run = &aftereffect.LastRun{At: time.Now(), Trigger: c.trigger(t), Checks: int(b.judged.Load()), Sweep: c.sweep}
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
	rep.add(t.Number, found, t.Run)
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
// issue with no kind label and no target finding is not checked.
func (c ghCommand) findings(gh aftereffect.Client, b blobChecker, t target, kinds map[string]issueKind) (target, []string, string) {
	if c.kinds == nil {
		return t, c.judge(t, gh, b), ""
	}
	k, labelErrs, ok := classify(t, kinds)
	targetErrs := c.targetErrors(t, b)
	if !ok && skipsUnlabeled(t, targetErrs) {
		return t, nil, fmt.Sprintf("#%d has no issue kind label, so it is not checked.", t.Number)
	}
	if !ok {
		t.Kind = unlabeledKind
		return t, targetErrs, ""
	}
	t.Kind = k.label
	return t, slices.Concat(labelErrs, targetErrs, k.judge(t, gh, b)), ""
}

// unlabeledKind is the kind a verdict names for an issue with no kind
// label, which only its target checks judge.
const unlabeledKind = "Unlabeled issue"

// judge runs the declared checks on the target's body and its links.
func (c ghCommand) judge(t target, gh aftereffect.Client, b blobChecker) []string {
	errs := c.judgeBody(t, gh, b)
	if c.links != nil {
		b.judged = nil // checks on linked issues judge them, not t
		errs = append(errs, c.links(t, gh, b)...)
	}
	return errs
}

// judgeBody runs the declared checks on the target's body.
func (c ghCommand) judgeBody(t target, gh aftereffect.Client, b blobChecker) []string {
	if c.args != nil {
		b.extra = c.args(t, gh)
	}
	return b.judge(c.docOf(b.root, t), c.checks, t.Body)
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

// prTargets is the triggering PR, or every open PR on workflow_dispatch, each
// marked when the event's repo is private.
func prTargets(ev ghEvent, gh aftereffect.Client, _ blobChecker) ([]target, error) {
	prs, err := eventPRs(ev, gh)
	for i := range prs {
		prs[i].Private = ev.Repository.Private
	}
	return prs, err
}

// eventPRs reads the PRs the event asks to judge.
func eventPRs(ev ghEvent, gh aftereffect.Client) ([]target, error) {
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
	t.Title, t.Body, t.Author, t.CreatedAt = now.Title, now.Body, now.Author, now.CreatedAt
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
	Repository struct {
		Private bool `json:"private"`
	} `json:"repository"`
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

// prArgs names PR t by title and owner/repo#N to pr-native-stack. That body
// check asks GitHub whether a stacked PR sits in a native stack.
func prArgs(t target, gh aftereffect.Client) map[string][]string {
	return map[string][]string{"pr-native-stack": {"--title", t.Title, "--pr", gh.Repo() + "#" + strconv.Itoa(t.Number)}}
}
