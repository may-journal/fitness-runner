package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/metadata"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

const zeroSha = "0000000000000000000000000000000000000000"

// planReads holds the push's PR and Plan reads, so each is read once and
// local-branch judges the same reads. hookPrePush opens it with the push's
// deadline.
var planReads *metadata.PushPlans

// hookPrePush blocks each push update, chore and docs aside, whose branch has
// an open PR closing no approved Plan. Reads share one deadline, and a gate
// that cannot finish refuses the push.
func hookPrePush() int {
	ctx, cancel := metadata.PushContext()
	defer cancel()
	planReads = metadata.NewPushPlans(ctx)
	// A deadline inherited from a Claude hook would cut the gate short.
	_ = os.Unsetenv(deadlineEnv)
	updates, err := readUpdates()
	if err != nil {
		fmt.Fprintln(os.Stderr, "pre-push: cannot read push updates:", err)
		return 1
	}
	if code := gateUpdates(updates); code != 0 {
		return code
	}
	if code := checkPushedBranches(updates); code != 0 {
		return code
	}
	return runPushLocal(updates)
}

// readUpdates reads the push's ref update lines from stdin.
func readUpdates() ([]string, error) {
	s := bufio.NewScanner(os.Stdin)
	var updates []string
	for s.Scan() {
		updates = append(updates, s.Text())
	}
	return updates, s.Err()
}

// gateUpdates applies the Plan gate to each update, unless plan-trailer is
// off.
func gateUpdates(updates []string) int {
	gated := !disabledCheck("plan-trailer")
	for _, line := range updates {
		if code := gateRef(gated, line); code != 0 {
			return code
		}
	}
	return 0
}

// runPushLocal runs the repo's .githooks/pre-push.local unless the push only
// deletes branches.
func runPushLocal(updates []string) int {
	if allDeletes(updates) {
		return 0
	}
	return runLocalHook(".githooks/pre-push.local")
}

// allDeletes reports whether every push update deletes its remote ref, which
// has nothing for the repo's own pre-push.local to test.
func allDeletes(updates []string) bool {
	for _, u := range updates {
		if f := strings.Fields(u); len(f) >= 2 && f[1] != zeroSha {
			return false
		}
	}
	return true
}

// checkPushedBranches runs one meta-check over the actual pushed destinations.
func checkPushedBranches(updates []string) int {
	branches := gitx.PushedBranches(updates)
	if len(branches) == 0 || disabledCheck("local-branch") {
		return 0
	}
	data, err := json.Marshal(branches)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pre-push:", err)
		return 1
	}
	// The handoff only saves reads, so local-branch reads from GitHub without it.
	if cleanup, err := planReads.Handoff(); err == nil {
		defer cleanup()
	}
	_ = os.Setenv("FITNESS_INTERNAL_HOOK", "pre-push")
	_ = os.Setenv("FITNESS_PUSH_BRANCHES", string(data))
	return run([]string{"--require=" + localBranch, localBranch})
}

// gateRef applies the Plan gate to one ref update, unless external
// disabledChecks turned plan-trailer off, which turns the gate off too.
func gateRef(gated bool, line string) int {
	if !gated {
		return 0
	}
	return checkRefUpdate(line)
}

// disabledCheck reports whether the repo's external disabledChecks names
// name, so a hook skips it.
func disabledCheck(name string) bool {
	cfg, err := loadConfig(".")
	return err == nil && turnedOff(cfg, name)
}

// checkRefUpdate gates one "local_ref local_sha remote_ref remote_sha" line: a
// deletion or an all-chore/docs push passes, and any other goes to gatePlans.
func checkRefUpdate(line string) int {
	f := strings.Fields(line)
	if len(f) < 4 || f[1] == zeroSha {
		return 0
	}
	subjects, err := pushedSubjects(f[1], f[3])
	if err != nil {
		report.Error("fitness setup", err)
		return 1
	}
	if allChoreDocsSubjects(subjects) {
		return 0
	}
	return gatePlans(f[2])
}

// gatePlans passes when the pushed branch's open PR closes an approved Plan
// Issue. A branch with no open PR yet passes, as does a tag, since the PR
// check gates the Plan later.
func gatePlans(remoteRef string) int {
	branch, ok := strings.CutPrefix(remoteRef, "refs/heads/")
	if !ok {
		return 0
	}
	if !gateOnline() {
		return 1
	}
	plans, pr, err := planReads.PRPlans(".", branch)
	if err != nil {
		return unreadPR(branch, err)
	}
	if pr == "" {
		fmt.Fprintln(os.Stderr, "pre-push: info: "+branch+" has no open PR yet, so its PR check gates the Plan.")
		return 0
	}
	return checkPlanApproval(plans, pr)
}

// unreadPR refuses a push whose PR read failed. Past the deadline it prints
// one line naming the host, else the read's error.
func unreadPR(branch string, err error) int {
	if late := planReads.TimedOut(); late != "" {
		fmt.Fprintln(os.Stderr, "pre-push: "+late+"; check the network or proxy, then push again.")
		return 1
	}
	fmt.Fprintf(os.Stderr, "pre-push: cannot read the open PR for %s: %v\n", branch, err)
	return 1
}

// pushedSubjects reads the subjects of the commits a ref update pushes;
// none means nothing to gate. A stalled git call returns its error.
func pushedSubjects(local, remote string) ([]string, error) {
	commits, err := commitsOf(local, remote)
	if len(commits) == 0 {
		return nil, err
	}
	return readSubjects(commits)
}

// commitsOf lists the commits a ref update pushes that no origin ref holds,
// keeping commits merged in from main out of the gate. A failed run reads
// as none, and a stalled one returns its error.
func commitsOf(local, remote string) ([]string, error) {
	if remote == zeroSha {
		remote = ""
	}
	return stalledOnly(gitx.Repo(".").ToPush(local, remote))
}

// allChoreDocsSubjects reports whether every pushed commit is a chore, docs,
// or merge commit. A merge is exempt because the commits it brings in are
// gated on their own.
func allChoreDocsSubjects(subjects []string) bool {
	for _, s := range subjects {
		if !strings.HasPrefix(s, "chore") && !strings.HasPrefix(s, "docs") && !strings.HasPrefix(s, "Merge ") {
			return false
		}
	}
	return true
}

// readSubjects returns each commit's subject line, in order, from one git
// run. A commit git cannot read gets an empty subject, which is never exempt.
func readSubjects(commits []string) ([]string, error) {
	log, err := logCommits(commits, "%H%x1f%s%x1e")
	if err != nil {
		return nil, err
	}
	byHash := map[string]string{}
	for _, record := range strings.Split(log, "\x1e") {
		if hash, subject, ok := strings.Cut(strings.TrimLeft(record, "\n"), "\x1f"); ok {
			byHash[hash] = strings.TrimSpace(subject)
		}
	}
	subjects := make([]string, len(commits))
	for i, c := range commits {
		subjects[i] = byHash[c]
	}
	return subjects, nil
}

// logCommits formats exactly the given commits, in order, in one git run using
// --no-walk and --stdin; a failed run reads as no output.
func logCommits(commits []string, format string) (string, error) {
	return stalledOnly(gitx.Repo(".").Log(commits, format))
}

// checkPlanApproval passes a push when its PR closes an approved Plan or Bug
// of the repo's owner. It refuses the push once the deadline for GitHub reads
// passes.
func checkPlanApproval(plans []gitx.PlanRef, pr string) int {
	if len(plans) == 0 {
		fmt.Fprintln(os.Stderr, "pre-push: "+pr+" closes no Plan.")
		fmt.Fprintln(os.Stderr, "  The PR body must close the approved Plan: 'Closes #NN', or 'Closes <owner>/<repo>#NN' for a Plan in another repo of this owner.")
		fmt.Fprintln(os.Stderr, "  Or push only chore/docs commits.")
		return 1
	}
	owner, _, _ := strings.Cut(gitx.OriginSlug("."), "/")
	approvers := planApprovers()
	refusals, late := refusalsAmong(plans, owner, approvers)
	switch {
	case late != "":
		fmt.Fprintln(os.Stderr, "pre-push: "+late+"; check the network or proxy, then push again.")
	case len(refusals) < len(plans):
		return 0
	default:
		refuseUnapproved(plans, refusals, owner, approvers)
	}
	return 1
}

// refusalsAmong says why each candidate, read in turn, is refused. It stops
// at the first that passes, or past the push's deadline with its line.
func refusalsAmong(plans []gitx.PlanRef, owner string, approvers []string) ([]metadata.Refusal, string) {
	var refusals []metadata.Refusal
	for _, p := range plans {
		why := foreign
		if ownPlan(p, owner) {
			why = planReads.Refused(p, approvers)
		}
		if why == metadata.Passes {
			return refusals, ""
		}
		if late := planReads.TimedOut(); late != "" {
			return refusals, late
		}
		refusals = append(refusals, why)
	}
	return refusals, ""
}

// foreign is the refusal of an issue of another owner, which is never read.
const foreign metadata.Refusal = -1

// planApprovers is the planApprovers setting: the logins whose comment saying
// approve counts, or by default the repo's owner and its org's members. A bot or
// the account pushing never counts, so an agent cannot approve its own Plan.
func planApprovers() []string {
	if cfg, err := loadConfig("."); err == nil && cfg != nil {
		return cfg.PlanApprovers
	}
	return nil
}

// approverNames says who may approve: the listed logins, or with no list
// the repo's owner and its org's members.
func approverNames(approvers []string) string {
	if len(approvers) == 0 {
		return "the repo's owner or an org member (planApprovers is unset)"
	}
	return "one of planApprovers: " + strings.Join(approvers, ", ")
}

// refuseUnapproved explains a refusal: it lists the candidates and gives
// each its own reason.
func refuseUnapproved(plans []gitx.PlanRef, refusals []metadata.Refusal, owner string, approvers []string) {
	names := make([]string, len(plans))
	for i, p := range plans {
		names[i] = planName(p)
	}
	fmt.Fprintln(os.Stderr, "pre-push: no approved Plan or Bug among ("+strings.Join(names, " ")+").")
	for i, p := range plans {
		fmt.Fprintf(os.Stderr, "  %s is refused: %s\n", planName(p), refusalReason(p, refusals[i], owner, approvers))
	}
}

// refusalReason says in a sentence why p does not let the push through.
func refusalReason(p gitx.PlanRef, why metadata.Refusal, owner string, approvers []string) string {
	switch why {
	case foreign:
		return fmt.Sprintf("only a Plan or Bug owned by %q counts here.", owner)
	case metadata.Unread:
		return "GitHub did not answer a read of it."
	case metadata.WrongLabel:
		return "it is labelled " + labelNames(planReads.Labels(p)) + ", but only a " + strings.Join(metadata.ApprovalLabels, " or ") + " can be approved."
	case metadata.AgentsOnly:
		return "only agents approved it. Agents can't approve their own Plans or Bugs: an approval by a bot or by " + pusherName(planReads.Pusher()) + " never counts. The owner must approve it."
	}
	return "no comment says approved, in any form or with a typo, from " + approverNames(approvers) + "."
}

// labelNames lists labels for a refusal, or says there are none.
func labelNames(labels []string) string {
	if len(labels) == 0 {
		return "nothing"
	}
	return strings.Join(labels, ", ")
}

// pusherName names the account pushing in a refusal, or says gh could not.
func pusherName(login string) string {
	if login == "" {
		return "the account pushing (gh could not say which)"
	}
	return "the account pushing (" + login + ")"
}

// planName names p in a refusal: the number alone for a Plan of this repo,
// else owner/repo#number.
func planName(p gitx.PlanRef) string {
	if p.Qualified() {
		return p.String()
	}
	return p.Number
}

// ownPlan reports whether p may approve a push to a repo of owner. A bare Plan
// always may, and a qualified one only from the same owner.
func ownPlan(p gitx.PlanRef, owner string) bool {
	return !p.Qualified() || (owner != "" && strings.EqualFold(p.Owner, owner))
}
