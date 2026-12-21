package metadata

import (
	"bytes"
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
	"sync"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/changelog"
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
		next := checkBranch(ctx, root, branch, branches, clients)
		result.Errors = append(result.Errors, next.Errors...)
		result.Info = append(result.Info, next.Info...)
		result.FilesChecked += next.FilesChecked
		result.UseCases += next.UseCases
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

func checkBranch(ctx context.Context, root string, branch gitx.BranchContext, pushed []gitx.BranchContext, clients repoClients) checkkit.Result {
	defer startHeads(ctx, root, clients)()
	pr, repo, err := pushedPR(ctx, root, branch.Name)
	if err != nil || pr == nil {
		return noBranchPR(root, branch.Name, err)
	}
	gh := clients.get(ctx, repo)
	seedClosing(ctx, pr.Closing, repo, clients)
	b := blobChecker{root: root}
	// One body check may read GitHub again, so the rest runs beside it.
	t := pr.Target
	body := beside(func() []string { return ghCommands["pr-check"].judgeBody(t, gh, b) })
	defer body()
	closed := b.closedIssues(pr.Body)
	go readIssues(uniqueIssues(closed), gh)
	pr.BaseSHA = currentBase(ctx, root, repo, branch.Tip, pr, pushed)
	plans, err := readBranch(ctx, root, repo, branch.Tip, pr)
	if err != nil {
		return branchReadResult(err)
	}
	own, others := localPlans(plans, repo)
	nums := uniqueIssues(append(closed, own...))
	readAhead(pr, nums, gh)
	links := beside(func() []string { return prLinks(pr.Target, gh, b) })
	issues, readErrs := readIssues(nums, gh)
	judged := planVerdicts{}
	judged.judge(issues, repo, b)
	readErrs = append(readErrs, judged.judgeOthers(ctx, others, clients, b)...)
	errs := reportBranchPR(pr, append(body(), links()...), len(closed) > 0)
	_, _ = os.Stderr.Write(judged.said.Bytes())
	errs, info := splitInfo(slices.Concat(errs, readErrs, judged.errs))
	return checkkit.Result{Ok: len(errs) == 0, Errors: errs, Info: info, FilesChecked: 1 + judged.issues, UseCases: 1 + judged.plans}
}

// beside starts f in the background, and the func it returns waits for f's
// answer.
func beside[T any](f func() T) func() T {
	answer := sync.OnceValue(f)
	go answer()
	return answer
}

// readAhead starts the GitHub reads the judgments below ask for, side by
// side. The client keeps each answer, so each judgment finds its own waiting.
func readAhead(pr *branchPR, issues []int, gh aftereffect.Client) {
	go readIssues(issues, gh)
	if pr.EntryFiles != nil && len(addedEntries(*pr.EntryFiles)) > 0 {
		go gh.OpenHeads()
	}
}

// seedClosing hands each issue the PR read brought to its repo's client, so
// judging the PR's Plans reads none of them again.
func seedClosing(ctx context.Context, closing []closingIssue, base string, clients repoClients) {
	for _, issue := range closing {
		clients.get(ctx, cmp.Or(issue.Repo, base)).Seed(issue.Number, issue.Body, issue.Labels)
	}
}

// startHeads reads origin's open PR heads beside the PR read, until stop,
// when the branch adds a changelog entry.
func startHeads(ctx context.Context, root string, clients repoClients) (stop func()) {
	repo := gitx.OriginSlug(root)
	if repo == "" {
		return func() {}
	}
	return clients.get(ctx, repo).PrefetchHeads(ctx, func(ctx context.Context) bool { return addsEntries(ctx, root) })
}

// addsEntries reports whether HEAD adds a changelog entry file since it left
// origin's default branch. Without that branch it says no, and the read
// starts once the PR names its base.
func addsEntries(ctx context.Context, root string) bool {
	out, err := exec.CommandContext(ctx, "git", "-C", root, "diff", "--name-only", "--diff-filter=A", "origin/HEAD...HEAD", "--", changelog.EntryDir).Output()
	return err == nil && len(bytes.TrimSpace(out)) > 0
}

// planVerdicts counts the issues and Plans judged for a branch, with their
// findings and the report to print after the PR's.
type planVerdicts struct {
	issues, plans int
	errs          []string
	said          bytes.Buffer
}

// judgeOthers judges the Plans the branch names in other repos of its
// owner, each read from its own repo, in repo order. It returns the reads
// that failed.
func (v *planVerdicts) judgeOthers(ctx context.Context, others map[string][]int, clients repoClients, b blobChecker) []string {
	var failed []string
	for _, other := range slices.Sorted(maps.Keys(others)) {
		issues, readErrs := readIssues(uniqueIssues(others[other]), clients.get(ctx, other))
		failed = append(failed, readErrs...)
		v.judge(issues, other, b)
	}
	return failed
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
	pr.EntryFilesAt = func(head string) ([]aftereffect.FileChange, error) {
		return branchEntryNames(ctx, root, head, pr)
	}
	return plans, cmp.Or(errs...)
}

// noBranchPR is the result for a branch whose PR read failed or found no
// open PR. Either skips the branch.
func noBranchPR(root, branch string, err error) checkkit.Result {
	if err == nil {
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

// reportBranchPR prints the PR's findings, errs, and returns them. closes
// says whether its body links an issue it closes.
func reportBranchPR(pr *branchPR, errs []string, closes bool) []string {
	fmt.Fprintf(os.Stderr, "PR: %s\n", pr.URL)
	rep := newTargetReport("pr-check", "pull")
	rep.output = os.Stderr
	rep.add(pr.Number, errs, nil)
	rep.finish()
	if !closes {
		fmt.Fprintln(os.Stderr, "branch-check: no closing issue links; PR closing-link rules still apply.")
	}
	return errs
}

// judge judges each Plan among issues of repo, and leaves ordinary issues
// to the PR's checklist rules.
func (v *planVerdicts) judge(issues []linkedIssue, repo string, b blobChecker) {
	rep := newTargetReport("plan-check", "issues")
	rep.output = &v.said
	v.issues += len(issues)
	for _, issue := range issues {
		fmt.Fprintf(&v.said, "Issue: https://github.com/%s/issues/%d\n", repo, issue.number)
		if !aftereffect.HasLabel(issue.labels, "Plan") {
			continue
		}
		findings := b.judge(checkkit.IssueBodyPath("Plan"), planChecks, issue.body)
		rep.add(issue.number, findings, nil)
		v.errs = append(v.errs, findings...)
	}
	if len(rep.targets) > 0 {
		v.plans += len(rep.targets)
		rep.finish()
	}
}

// currentBase is the base commit GitHub diffs from once pushed: the pushed tip
// of the base branch, else the fetched base.
func currentBase(ctx context.Context, root, repo, tip string, pr *branchPR, pushed []gitx.BranchContext) string {
	if pr.BaseSHA == "" || !strings.EqualFold(pr.Source, repo) {
		return pr.BaseSHA
	}
	if base := pushedTip(pushed, pr.Base); base != "" {
		return base
	}
	return fetchedBase(ctx, root, tip, pr)
}

// pushedTip is the tip this push gives branch, or empty when it leaves it be.
// The API's base and the fetched one predate the push, so they would count a
// rebased lower PR's commits as the upper PR's.
func pushedTip(pushed []gitx.BranchContext, branch string) string {
	i := slices.IndexFunc(pushed, func(b gitx.BranchContext) bool { return b.Name == branch })
	if i < 0 {
		return ""
	}
	return pushed[i].Tip
}

// fetchedBase is the newer of the fetched base branch and the API's base
// commit. When a stack rebase left them apart, it is the one tip holds.
func fetchedBase(ctx context.Context, root, tip string, pr *branchPR) string {
	fetched := gitx.FetchedBase(ctx, root, pr.Base)
	switch {
	case fetched == "":
		return pr.BaseSHA
	case contains(ctx, root, fetched, pr.BaseSHA):
		return fetched
	case contains(ctx, root, pr.BaseSHA, fetched):
		return pr.BaseSHA
	}
	return heldBase(ctx, root, tip, fetched, pr.BaseSHA)
}

// heldBase is whichever of two rewritten bases tip holds, else the fetched
// one. A base tip lacks would count others' work as tip's.
func heldBase(ctx context.Context, root, tip, fetched, api string) string {
	if !contains(ctx, root, tip, fetched) && contains(ctx, root, tip, api) {
		return api
	}
	return fetched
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
