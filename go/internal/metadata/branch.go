package metadata

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// LocalBranch judges live metadata through the normal check result protocol.
func LocalBranch(root string, args []string) (checkkit.Result, error) {
	if len(args) != 0 {
		return checkkit.Fail(0, "usage: fitness branch-check"), nil
	}
	ctx, cancel := context.WithDeadline(context.Background(), pushDeadline())
	defer cancel()
	warmBranchReads(ctx, root)
	if skip, ok := skipBranch(root); ok {
		return skip, nil
	}
	branches, err := branchContexts(ctx, root)
	if err != nil {
		return branchReadResult(err), nil
	}
	result := checkkit.Pass(0)
	clients := repoClients{}
	for _, branch := range branches {
		next := checkBranch(ctx, root, branch, clients)
		result.Errors = append(result.Errors, next.Errors...)
		result.Info = append(result.Info, next.Info...)
		result.FilesChecked += next.FilesChecked
	}
	result.Ok = len(result.Errors) == 0
	return result, nil
}

// skipBranch is local-branch's result without reading GitHub when the repo has
// no branch context or the runner found GitHub's API unreachable.
func skipBranch(root string) (checkkit.Result, bool) {
	if !localBranchApplicable(root) {
		fmt.Fprintln(os.Stderr, "local-branch: no local GitHub branch context; skipped.")
		return checkkit.Pass(0), true
	}
	if note := checkkit.Offline("the PR and Plan reads"); note != "" {
		return checkkit.Info(0, note), true
	}
	return checkkit.Result{}, false
}

func localBranchApplicable(root string) bool {
	return !report.Enabled() && os.Getenv("FITNESS_INTERNAL_HOOK") != "pre-commit" && gitx.OriginSlug(root) != ""
}

// repoClients holds one client per repo, so one push's branches share issue
// reads and the gate's handoff is read once.
type repoClients map[string]aftereffect.Client

func (c repoClients) get(ctx context.Context, repo string) aftereffect.Client {
	gh, ok := c[repo]
	if !ok {
		gh = aftereffect.ReadOnlyClient(ctx, repo)
		seedPushIssues(gh, repo)
		c[repo] = gh
	}
	return gh
}

func checkBranch(ctx context.Context, root string, branch gitx.BranchContext, clients repoClients) checkkit.Result {
	hint := readHint(root, branch.Name)
	startHinted(ctx, hint, clients)
	pr, repo, err := pushedPR(ctx, root, branch.Name)
	if err != nil || pr == nil {
		return noBranchPR(root, branch.Name, hint, err)
	}
	gh := clients.get(ctx, repo)
	b := blobChecker{root}
	closed := b.closedIssues(pr.Body)
	go readIssues(uniqueIssues(closed), gh)
	pr.BaseSHA = currentBase(ctx, root, repo, pr)
	plans, err := readBranch(ctx, root, repo, branch.Tip, pr)
	if err != nil {
		return branchReadResult(err)
	}
	own, others := localPlans(plans, repo)
	nums := uniqueIssues(append(closed, own...))
	heads := readAhead(pr, nums, gh)
	keepHint(root, branch.Name, hint, branchHint{Repo: repo, Issues: nums, Heads: heads})
	errs := judgeBranchPR(pr, gh, b)
	issues, readErrs := readIssues(nums, gh)
	errs = append(errs, readErrs...)
	errs = append(errs, judgeBranchPlans(issues, repo, b)...)
	otherErrs, otherChecked := judgeOtherPlans(ctx, others, clients, b)
	errs = append(errs, otherErrs...)
	errs, info := splitInfo(errs)
	return checkkit.Result{Ok: len(errs) == 0, Errors: errs, Info: info, FilesChecked: 1 + len(issues) + otherChecked}
}

// readAhead starts the GitHub reads the judgments below ask for, side by
// side, and reports whether the open heads are among them. The client
// keeps each answer, so each judgment finds its own waiting.
func readAhead(pr *branchPR, issues []int, gh aftereffect.Client) (heads bool) {
	go readIssues(issues, gh)
	heads = pr.EntryFiles != nil && len(addedEntries(*pr.EntryFiles)) > 0
	if heads {
		go gh.OpenHeads()
	}
	return heads
}

// judgeOtherPlans judges the Plans the branch names in other repos of its
// owner, each read from its own repo, in repo order.
func judgeOtherPlans(ctx context.Context, others map[string][]int, clients repoClients, b blobChecker) ([]string, int) {
	var errs []string
	checked := 0
	for _, other := range slices.Sorted(maps.Keys(others)) {
		issues, readErrs := readIssues(uniqueIssues(others[other]), clients.get(ctx, other))
		errs = append(append(errs, readErrs...), judgeBranchPlans(issues, other, b)...)
		checked += len(issues)
	}
	return errs, checked
}

// readBranch reads the branch's Plan trailers, entry files and commits
// from git side by side. It gives pr the local tip's entry files and
// commits, so pr-check judges them before the push.
func readBranch(ctx context.Context, root, repo, tip string, pr *branchPR) ([]gitx.PlanRef, error) {
	var plans []gitx.PlanRef
	var files []aftereffect.FileChange
	var commits []string
	errs := par.Map(3, 3, func(i int) (err error) {
		switch i {
		case 0:
			plans, err = branchPlans(ctx, root, repo, tip, pr)
		case 1:
			files, err = branchEntryFiles(ctx, root, tip, pr)
		default:
			commits, err = branchCommits(ctx, root, tip, pr)
		}
		return err
	})
	pr.EntryFiles, pr.Commits = &files, &commits
	return plans, cmp.Or(errs...)
}

// noBranchPR is the result for a branch whose PR read failed or found no
// open PR. Either skips the branch, and no open PR drops its hint.
func noBranchPR(root, branch string, hint branchHint, err error) checkkit.Result {
	if err == nil {
		keepHint(root, branch, hint, branchHint{})
		fmt.Fprintf(os.Stderr, "branch-check: no open PR for %s:%s; skipped.\n", gitx.OriginSlug(root), branch)
	}
	return branchReadResult(err)
}

// branchReadResult is the result of a read that failed with err: info for
// an internal error that blames the environment, else a failure.
func branchReadResult(err error) checkkit.Result {
	if err == nil {
		return checkkit.Pass(0)
	}
	line := fmt.Sprintf("%v; check gh authentication and network access, then retry fitness branch-check", err)
	if checkkit.IsInternal(err) && !errors.Is(err, errManyPRs) {
		return checkkit.Info(0, line)
	}
	return checkkit.Fail(0, line)
}

// BranchChecks are the checks branch-check judges the branch's PR and Plan
// with: the PR body's, its title's and links', and the Plan body's.
func BranchChecks() []string {
	return unique(slices.Concat(PRBodyChecks, []string{"semantic-commit", "pr-closes-issue", "issue-checklist"}, planChecks))
}

func judgeBranchPR(pr *branchPR, gh aftereffect.Client, b blobChecker) []string {
	fmt.Fprintf(os.Stderr, "PR: %s\n", pr.URL)
	rep := newTargetReport("pr-check", "pull")
	rep.output = os.Stderr
	errs := ghCommands["pr-check"].judge(pr.Target, gh, b)
	rep.add(pr.Number, errs)
	rep.finish()
	if len(b.closedIssues(pr.Body)) == 0 {
		fmt.Fprintln(os.Stderr, "branch-check: no closing issue links; PR closing-link rules still apply.")
	}
	return errs
}

// judgeBranchPlans leaves ordinary issues to the PR's checklist rules.
func judgeBranchPlans(issues []linkedIssue, repo string, b blobChecker) []string {
	rep := newTargetReport("plan-check", "issues")
	rep.output = os.Stderr
	var errs []string
	for _, issue := range issues {
		fmt.Fprintf(os.Stderr, "Issue: https://github.com/%s/issues/%d\n", repo, issue.number)
		if !aftereffect.HasLabel(issue.labels, "Plan") {
			continue
		}
		findings := b.judge(checkkit.IssueBodyPath("Plan"), planChecks, issue.body)
		rep.add(issue.number, findings)
		errs = append(errs, findings...)
	}
	if len(rep.targets) > 0 {
		rep.finish()
	}
	return errs
}

// currentBase is the base commit GitHub will diff from once pushed, replaced by
// the fetched base branch since the API's moves on push.
func currentBase(ctx context.Context, root, repo string, pr *branchPR) string {
	if pr.BaseSHA == "" || !strings.EqualFold(pr.Source, repo) {
		return pr.BaseSHA
	}
	if fetched := gitx.FetchedBase(ctx, root, pr.Base); fetched != "" && contains(ctx, root, fetched, pr.BaseSHA) {
		return fetched
	}
	return pr.BaseSHA
}

// contains reports whether commit is in the history of tip.
func contains(ctx context.Context, root, tip, commit string) bool {
	return exec.CommandContext(ctx, "git", "-C", root, "merge-base", "--is-ancestor", commit, tip).Run() == nil
}

// branchPlans uses the base commit from currentBase, even when origin is a
// stale fork.
func branchPlans(ctx context.Context, root, repo, tip string, pr *branchPR) ([]gitx.PlanRef, error) {
	if pr.BaseSHA == "" {
		return nil, checkkit.Internal(fmt.Errorf("GitHub PR response has no base commit; retry fitness branch-check"))
	}
	cmd := exec.CommandContext(ctx, "git", "-C", root, "log", "--format=%B", pr.BaseSHA+".."+tip, "--")
	out, err := cmd.Output()
	if err != nil {
		return nil, checkkit.Internal(fmt.Errorf("cannot read branch Plan trailers from base commit %s; fetch %s from https://github.com/%s.git and retry: %w", pr.BaseSHA, pr.Base, repo, err))
	}
	return gitx.PlanNumbers(string(out)), nil
}

// localPlans splits the branch's Plans into repo's issue numbers and its owner's
// other-repo Plans, omitting other owners the push gate refuses.
func localPlans(plans []gitx.PlanRef, repo string) ([]int, map[string][]int) {
	var nums []int
	others := map[string][]int{}
	for _, p := range plans {
		n, _ := strconv.Atoi(p.Number)
		switch home := planHome(p, repo); home {
		case "":
			nums = append(nums, n)
		case otherOwner:
		default:
			others[home] = append(others[home], n)
		}
	}
	return nums, others
}

// otherOwner is planHome's answer for a Plan of another owner.
const otherOwner = "-"

// planHome names the repo that holds p: "" for repo itself, otherOwner for
// a repo of another owner, else that repo's owner/repo.
func planHome(p gitx.PlanRef, repo string) string {
	owner, _, _ := strings.Cut(repo, "/")
	switch {
	case !p.Qualified() || strings.EqualFold(p.Slug(), repo):
		return ""
	case !strings.EqualFold(p.Owner, owner):
		return otherOwner
	}
	return p.Slug()
}

func uniqueIssues(nums []int) []int {
	seen := map[int]bool{}
	var unique []int
	for _, n := range nums {
		if !seen[n] {
			unique = append(unique, n)
			seen[n] = true
		}
	}
	return unique
}

// branchOutput runs gh under the whole run's remote-read deadline, reporting a
// timeout, missing gh, or auth or network failure as checkkit.Internal.
func branchOutput(ctx context.Context, root string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = root
	o := checkkit.ExecCombined(cmd)
	if ctx.Err() != nil {
		return nil, checkkit.Internal(fmt.Errorf("GitHub reads timed out: %w", ctx.Err()))
	}
	if o.Err == nil {
		return []byte(o.Stdout), nil
	}
	err := fmt.Errorf("gh %s: %w: %s", args[0], o.Err, strings.TrimSpace(o.Stdout))
	if checkkit.GHEnvironment(o) {
		return nil, checkkit.Internal(err)
	}
	return nil, err
}
