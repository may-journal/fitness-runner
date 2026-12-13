package metadata

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// pushPlansEnv names the file through which the pre-push gate hands
// local-branch the PRs and Plans it read.
const pushPlansEnv = "FITNESS_PUSH_PLANS_FILE"

// defaultApprovers are the associations GitHub gives the repo's owner and
// its org's members, who may approve when planApprovers is unset.
var defaultApprovers = []string{"OWNER", "MEMBER"}

// PushDeadline bounds every GitHub read one push makes, the gate's and
// local-branch's together, and any one GitHub read outside a push.
const PushDeadline = 30 * time.Second

// PushContext opens the deadline every GitHub read of one push shares.
func PushContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), PushDeadline)
}

// GitHubHost is the host gh reads from: GH_HOST, else github.com.
func GitHubHost() string {
	return cmp.Or(os.Getenv("GH_HOST"), "github.com")
}

// PushPlans are the PRs and Plans one push read successfully, each read
// once. A failed read is not kept, so a later ask tries GitHub again while
// the push's deadline lasts.
type PushPlans struct {
	ctx   context.Context
	reads map[string]planRead
	prs   map[string]pushPR
	// pusher is the login gh is signed in as, read once per push by Pusher.
	pusher     string
	pusherErr  error
	pusherOnce sync.Once
}

// pushPR is the gate's read of one pushed branch: its open PR, nil when it
// has none, and the base repo gh selects.
type pushPR struct {
	PR   *branchPR `json:"pr"`
	Repo string    `json:"repo"`
}

// planRead is one successful read and the issue number it read.
type planRead struct {
	number int
	view   aftereffect.IssueView
}

// handoff is what the gate hands local-branch: its process ID, which must be
// local-branch's parent, the push's deadline, and the Plans it read.
type handoff struct {
	Gate     int        `json:"gate"`
	Deadline time.Time  `json:"deadline"`
	Plans    []pushPlan `json:"plans"`
	// PRs are the gate's PR reads, by pushed branch name.
	PRs map[string]pushPR `json:"prs"`
}

// pushPlan is one handed-off read: the issue's repo, number, body and labels.
type pushPlan struct {
	Repo   string   `json:"repo"`
	Number int      `json:"number"`
	Body   string   `json:"body"`
	Labels []string `json:"labels"`
}

// NewPushPlans starts a push with no Plans read, whose reads all end when
// ctx, the push's deadline from PushContext, does.
func NewPushPlans(ctx context.Context) *PushPlans {
	return &PushPlans{ctx: ctx, reads: map[string]planRead{}, prs: map[string]pushPR{}}
}

// PRPlans finds the open PR from branch and returns the issues its body
// closes, in any spelling, with the PR's URL. The URL is empty when the
// branch has no open PR yet or origin is not on GitHub.
func (p *PushPlans) PRPlans(root, branch string) ([]gitx.PlanRef, string, error) {
	if gitx.OriginSlug(root) == "" {
		return nil, "", nil
	}
	pr, repo, err := discoverBranchPR(p.ctx, root, branch)
	if err != nil {
		return nil, "", err
	}
	p.prs[branch] = pushPR{PR: pr, Repo: repo}
	if pr == nil {
		return nil, "", nil
	}
	return gitx.ClosedRefs(pr.Body), pr.URL, nil
}

// TimedOut is one line naming the GitHub host and the deadline once the
// push's deadline has passed, else empty.
func (p *PushPlans) TimedOut() string {
	if p.ctx.Err() == nil {
		return ""
	}
	return fmt.Sprintf("%s did not answer within %s", GitHubHost(), PushDeadline)
}

// ApprovalLabels are the labels of an issue whose approval lets a push
// through; any other kind, such as Research, never does.
var ApprovalLabels = []string{"Plan", "Bug"}

// Refusal is why an issue a PR closes does not let its push through.
type Refusal int

const (
	// Passes: an allowed person approved the issue.
	Passes Refusal = iota
	// Unread: GitHub did not answer a read the verdict needs.
	Unread
	// WrongLabel: the issue has none of ApprovalLabels.
	WrongLabel
	// NoApproval: no allowed approver's comment says approve.
	NoApproval
	// AgentsOnly: every comment saying approve is a bot's or the pusher's.
	AgentsOnly
)

// Refused says why the issue ref names cannot pass a push. It is Passes once
// an allowed person, never a bot or the pusher, approves a labelled issue.
func (p *PushPlans) Refused(ref gitx.PlanRef, approvers []string) Refusal {
	key := strings.ToLower(ref.String())
	r, ok := p.reads[key]
	if !ok {
		r, ok = p.read(key, ref)
	}
	switch {
	case !ok:
		return Unread
	case !slices.ContainsFunc(r.view.Labels, approvalLabel):
		return WrongLabel
	}
	return p.byPerson(ref, r.view, approvers)
}

// approvalLabel reports whether label is among ApprovalLabels, in any case.
func approvalLabel(label string) bool {
	return slices.ContainsFunc(ApprovalLabels, func(l string) bool { return strings.EqualFold(l, label) })
}

// Labels are the labels read for the issue ref names, none when unread.
func (p *PushPlans) Labels(ref gitx.PlanRef) []string {
	return p.reads[strings.ToLower(ref.String())].view.Labels
}

// byPerson says whether an allowed approver, neither a bot nor the pusher,
// says approve on view. Only then does it ask GitHub for the Bots.
func (p *PushPlans) byPerson(ref gitx.PlanRef, view aftereffect.IssueView, approvers []string) Refusal {
	approving, why := p.approvals(view.Comments, approvers)
	if why != Passes {
		return why
	}
	bots, err := aftereffect.BotAuthors(p.ctx, cmp.Or(view.Repo(), ref.Slug()), ref.Number)
	if err != nil {
		return Unread
	}
	if slices.ContainsFunc(approving, func(c aftereffect.IssueComment) bool { return !bots[strings.ToLower(c.Author)] }) {
		return Passes
	}
	return AgentsOnly
}

// approvals are the comments by allowed people, not agents by login, that
// say approve, with AgentsOnly, NoApproval or Unread when there are none.
func (p *PushPlans) approvals(comments []aftereffect.IssueComment, approvers []string) ([]aftereffect.IssueComment, Refusal) {
	allowedSaying := slices.DeleteFunc(slices.Clone(comments), func(c aftereffect.IssueComment) bool {
		return !saysApproved(c.Body) || !allowed(c, approvers)
	})
	if len(allowedSaying) == 0 {
		return nil, NoApproval
	}
	approving := slices.DeleteFunc(slices.Clone(allowedSaying), p.byAgent)
	switch {
	case p.pusherErr != nil:
		return nil, Unread
	case len(approving) == 0:
		return nil, AgentsOnly
	}
	return approving, Passes
}

// byAgent reports whether c is a bot's by its login or the pusher's.
func (p *PushPlans) byAgent(c aftereffect.IssueComment) bool {
	return botLogin(c.Author) || p.pushedBy(c.Author)
}

// botLogin reports whether login is a bot's by its name, as the REST API
// spells an App's login.
func botLogin(login string) bool {
	return strings.HasSuffix(strings.ToLower(login), "[bot]")
}

// Pusher is the login of the account gh is signed in as, which pushes,
// read once per push; empty when gh cannot say.
func (p *PushPlans) Pusher() string {
	p.pusherOnce.Do(func() { p.pusher, p.pusherErr = aftereffect.ViewerLogin(p.ctx) })
	return p.pusher
}

// pushedBy reports whether login is the account pushing, by gh or git. Every
// login is when gh cannot say who pushes.
func (p *PushPlans) pushedBy(login string) bool {
	if p.Pusher(); p.pusherErr != nil {
		return true
	}
	return slices.ContainsFunc(append(gitIdentity(), p.pusher), func(id string) bool {
		return id != "" && strings.EqualFold(id, login)
	})
}

// gitIdentity is the logins git pushes under in this repo: user.name, and
// the login a GitHub noreply user.email names, such as 12+login@users.noreply.github.com.
func gitIdentity() []string {
	repo := gitx.Repo(".")
	name, _ := repo.Config("user.name")
	email, _ := repo.Config("user.email")
	local, found := strings.CutSuffix(strings.TrimSpace(email), "@users.noreply.github.com")
	if !found {
		local = ""
	}
	_, login, ok := strings.Cut(local, "+")
	if !ok {
		login = local
	}
	return []string{strings.TrimSpace(name), login}
}

// allowed reports whether c's author may approve, as a listed login or, with no
// list, the repo's owner or an org member.
func allowed(c aftereffect.IssueComment, approvers []string) bool {
	if len(approvers) == 0 {
		return slices.Contains(defaultApprovers, c.Association)
	}
	return slices.ContainsFunc(approvers, func(login string) bool { return strings.EqualFold(login, c.Author) })
}

// read asks GitHub for the Plan ref names and keeps a successful read.
func (p *PushPlans) read(key string, ref gitx.PlanRef) (planRead, bool) {
	v, err := aftereffect.ViewIssue(p.ctx, ref.Slug(), ref.Number)
	num, numErr := strconv.Atoi(ref.Number)
	if err = cmp.Or(err, numErr); err != nil {
		return planRead{}, false
	}
	r := planRead{number: num, view: v}
	p.reads[key] = r
	return r, true
}

// Handoff writes the reads to a file only this user can read or write and
// names it for local-branch. The returned func removes the file.
func (p *PushPlans) Handoff() (func(), error) {
	deadline, _ := p.ctx.Deadline()
	data, err := json.Marshal(handoff{Gate: os.Getpid(), Deadline: deadline, Plans: p.plans(), PRs: p.prs})
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp("", "fitness-push-plans-*.json")
	if err != nil {
		return nil, err
	}
	cleanup := func() {
		_ = os.Remove(f.Name())
		_ = os.Unsetenv(pushPlansEnv)
	}
	_, err = f.Write(data)
	if err = cmp.Or(err, f.Close()); err != nil {
		cleanup()
		return nil, err
	}
	_ = os.Setenv(pushPlansEnv, f.Name())
	return cleanup, nil
}

// plans lists the successful reads that name their repo.
func (p *PushPlans) plans() []pushPlan {
	var plans []pushPlan
	for _, r := range p.reads {
		if v := r.view; v.Repo() != "" {
			plans = append(plans, pushPlan{Repo: v.Repo(), Number: r.number, Body: v.Body, Labels: v.Labels})
		}
	}
	return plans
}

// seedPushIssues gives gh the pre-push gate's reads of repo's issues, so
// local-branch reads none of them again. Without a trusted handoff it adds
// nothing, and the issues are read from GitHub as usual.
func seedPushIssues(gh aftereffect.Client, repo string) {
	for _, plan := range handedPlans() {
		if strings.EqualFold(plan.Repo, repo) {
			gh.Seed(plan.Number, plan.Body, plan.Labels)
		}
	}
}

// handedPlans are the Plans the gate read, from a trusted handoff.
func handedPlans() []pushPlan {
	return trustedHandoff().Plans
}

// pushedPR is the open PR from branch and its base repo: the gate's read
// from a trusted handoff, else a read from GitHub.
func pushedPR(ctx context.Context, root, branch string) (*branchPR, string, error) {
	if read, ok := trustedHandoff().PRs[branch]; ok {
		return read.PR, read.Repo, nil
	}
	return discoverBranchPR(ctx, root, branch)
}

// pushDeadline is when local-branch's GitHub reads must end: what is left
// of the gate's deadline inside pre-push, else PushDeadline from now.
func pushDeadline() time.Time {
	own := time.Now().Add(PushDeadline)
	if handed := trustedHandoff().Deadline; !handed.IsZero() && handed.Before(own) {
		return handed
	}
	return own
}

// trustedHandoff reads the gate's handoff inside pre-push, trusting only a
// private file written by this process's parent.
func trustedHandoff() handoff {
	path := os.Getenv(pushPlansEnv)
	if os.Getenv("FITNESS_INTERNAL_HOOK") != "pre-push" || !privateFile(path) {
		return handoff{}
	}
	if h := readHandoff(path); h.Gate == os.Getppid() {
		return h
	}
	return handoff{}
}

// readHandoff decodes the handoff at path; an unreadable one is empty.
func readHandoff(path string) handoff {
	var h handoff
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &h) != nil {
		return handoff{}
	}
	return h
}

// privateFile reports whether path is a regular file no other user can
// read or write.
func privateFile(path string) bool {
	info, err := os.Lstat(path)
	return path != "" && err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o077 == 0
}
