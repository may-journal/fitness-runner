package requirements

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func Test0177_1(t *testing.T) {
	cases{
		{"each event the caller hears", func(t *testing.T) {
			t.Parallel()
			jobs := routerJobs(t)
			for _, c := range []struct {
				name  string
				event map[string]string
				want  []string
			}{
				{"an opened issue", routerEvent("issues", "opened", nil), []string{"issue-check"}},
				{"an edited issue", routerEvent("issues", "edited", nil), []string{"issue-check"}},
				{"a label added after the issue opened", routerEvent("issues", "labeled", map[string]string{"issue.created_at": "2026-01-02T03:04:05Z", "issue.updated_at": "2026-01-02T03:05:06Z"}), []string{"issue-check"}},
				{"a reopened issue", routerEvent("issues", "reopened", nil), []string{"issue-check"}},
				{"a new comment", routerEvent("issue_comment", "created", nil), []string{"comment-check"}},
				{"an edited comment", routerEvent("issue_comment", "edited", nil), []string{"comment-check"}},
				{"an edited review comment", routerReviewComment("edited", repoPR), []string{"comment-check", "pr-status"}},
				{"a deleted review comment", routerReviewComment("deleted", repoPR), []string{"pr-status"}},
				{"an edited review comment on a fork's PR", routerReviewComment("edited", "someone/example"), []string{"comment-check"}},
				{"a comment review", routerReview("commented", repoPR), []string{"comment-check", "pr-status"}},
				{"an approval, which also merges a native stack", routerReview("approved", repoPR), []string{"comment-check", "auto-merge", "pr-status"}},
				{"an approval of a fork's PR", routerReview("approved", "someone/example"), []string{"comment-check"}},
				{"a review requesting changes", routerReview("changes_requested", repoPR), []string{"comment-check", "pr-status"}},
				{"a dismissed approval", routerDismissal(repoPR), []string{"pr-status"}},
				{"a dismissed approval of a fork's PR", routerDismissal("someone/example"), nil},
				{"a draft marked ready", routerPull("ready_for_review", "main", repoPR, nil), []string{"auto-merge", "pr-status"}},
				{"a PR put back in draft", routerPull("converted_to_draft", "main", repoPR, nil), []string{"pr-status"}},
				{"a stacked PR put back in draft", routerPull("converted_to_draft", "photos-grid", repoPR, nil), []string{"pr-status"}},
				{"a closed stacked PR", routerPull("closed", "photos-grid", repoPR, nil), []string{"pr-status"}},
				{"a fork's draft marked ready", routerPull("ready_for_review", "main", "someone/example", nil), nil},
				{"a PR GitHub moved onto main", routerPull("edited", "main", repoPR, map[string]string{"changes.base": "photos-grid"}), []string{"auto-merge", "pr-status"}},
				{"a stacked PR moved onto another branch", routerPull("edited", "photos-list", repoPR, map[string]string{"changes.base": "photos-grid"}), []string{"org-fitness", "pr-status", "pr-status-suite"}},
				{"a PR whose body changed", routerPull("edited", "main", repoPR, nil), []string{"pr-status"}},
				{"a push to a PR into main", routerPull("synchronize", "main", repoPR, nil), []string{"pr-status"}},
				{"a push to a fork's PR", routerPull("synchronize", "main", "someone/example", nil), nil},
				{"a push to a stacked PR", routerPull("synchronize", "photos-grid", repoPR, nil), []string{"org-fitness", "pr-status", "pr-status-suite"}},
				{"an edit to a stacked PR", routerPull("edited", "photos-grid", repoPR, nil), []string{"org-fitness", "pr-status", "pr-status-suite"}},
				{"a new Dependabot PR", routerPull("opened", "main", repoPR, map[string]string{"pull_request.user.login": "dependabot[bot]"}), []string{"dependabot-pr", "dependabot-approve"}},
				{"a closed Dependabot PR", routerPull("closed", "main", repoPR, map[string]string{"pull_request.user.login": "dependabot[bot]"}), nil},
				{"the end of a run on a PR, a fork's too", routerEvent("workflow_run", "completed", map[string]string{"workflow_run.event": "pull_request"}), []string{"pr-status"}},
				{"the end of a run on a push", routerEvent("workflow_run", "completed", map[string]string{"workflow_run.event": "push"}), nil},
				{"an issue sweep", routerEvent("workflow_dispatch", "", map[string]string{"inputs.check": "issue-check"}), []string{"issue-check"}},
				{"a comment sweep", routerEvent("workflow_dispatch", "", map[string]string{"inputs.check": "comment-check"}), []string{"comment-check"}},
			} {
				routerHears(t, c.event)
				var ran []string
				for _, job := range jobs {
					if routerHolds(t, job.cond, c.event) {
						ran = append(ran, job.name)
					}
				}
				if !slices.Equal(ran, c.want) {
					t.Errorf("%s: the router ran %q, want %q", c.name, ran, c.want)
				}
			}
		}},
		{"every job of the router", func(t *testing.T) {
			t.Parallel()
			for _, job := range routerJobs(t) {
				if !strings.Contains(job.text, "\n    permissions:\n") {
					t.Errorf("router job %s takes the caller's whole token, want it to narrow its own permissions", job.name)
				}
				if strings.Contains(job.text, "\n    secrets:") && strings.Contains(job.text, "ref: ${{ inputs.ref }}") {
					t.Errorf("router job %s builds a ref with a secret, want no secret where a pull request's code may build", job.name)
				}
			}
		}},
		{"every job that reads a secret, on a runner that outlives it", func(t *testing.T) {
			t.Parallel()
			keyed := slices.DeleteFunc(callableJobs(t), func(job callableJob) bool { return !strings.Contains(job.text, "secrets.") })
			if len(keyed) < 5 {
				t.Errorf("read %d jobs with a secret, want each", len(keyed))
			}
			for _, job := range keyed {
				guardsSecret(t, job)
			}
			hasAll(t, "the pinned install", actionCIFetch(t, "pinned-fitness"), `run: echo "FITNESS_CACHE_DIR=$RUNNER_TEMP/fitness" >> "$GITHUB_ENV"`, "uses: may-journal/fitness-runner@v1\n", "install-only: 'true'\n")
		}},
		{"the jobs that write a PR's status", func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(routerCaller)
			mustDo(t, err)
			_, heard, _ := strings.Cut(string(raw), "\n  workflow_run:\n    workflows: [")
			heard, _, _ = strings.Cut(heard, "]")
			// The reusable PR check always skips in this repo.
			judges := slices.DeleteFunc(prWorkflowsAutoMerge(t), func(name string) bool { return name == "Fitness router" || name == "PR check (reusable)" })
			if got := strings.Split(heard, ", "); !slices.Equal(got, judges) {
				t.Errorf("the caller hears the end of %q, want each PR workflow but itself %q", got, judges)
			}
			router, err := os.ReadFile(routerWorkflow)
			mustDo(t, err)
			hasAll(t, "the router, which installs fitness itself", string(router), "\n  FITNESS_RELEASE_REPO: ${{ vars.FITNESS_RELEASE_REPO }}\n", "\n  FITNESS_CHECKS_REPO: ${{ vars.FITNESS_CHECKS_REPO }}\n")
			for _, job := range routerJobs(t) {
				if strings.HasPrefix(job.name, "pr-status") {
					hasAll(t, job.name, job.text, "queue: max", "continue-on-error: true", "uses: $/.github/actions/pr-status")
					absentText(t, job.text, "actions/checkout")
				}
			}
		}},
		{"a router run on an issue event, then one on another run's end, that passed", func(t *testing.T) {
			t.Parallel()
			for _, event := range []string{"issues", "workflow_run"} {
				run := map[string]string{"event_name": "workflow_run", "workflow_run.event": event, "workflow_run.conclusion": "success", "action": "completed",
					"pull_request.state": "", "pull_request.draft": "", "pull_request.auto_merge": ""}
				if runsAutoMerge(t, run) {
					t.Errorf("a passed router run on an event %s runs the Auto-merge job, want it skipped", event)
				}
			}
		}},
	}.run(t)
}

func Test0177_2(t *testing.T) {
	cases{
		{"a closed issue", func(t *testing.T) {
			t.Parallel()
			closed := routerEvent("issues", "closed", nil)
			routerHears(t, closed)
			var ran []string
			for _, job := range routerJobs(t) {
				if routerHolds(t, job.cond, closed) {
					ran = append(ran, job.name)
				}
			}
			if !slices.Equal(ran, []string{"close-check"}) {
				t.Errorf("a closed issue ran %q, want the close-check job alone", ran)
			}
		}},
		{"a sub-issue closed for any reason, whose one job also rejudges its parent", func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile("../../.github/workflows/close-check-reusable.yml")
			mustDo(t, err)
			if !strings.Contains(string(raw), "\n          command: close-check issue-check\n") {
				t.Error("the close-check job runs no issue-check, so a closed sub-issue leaves its parent's verdict stale")
			}
			if strings.Contains(string(raw), "\n    if: ") {
				t.Error("the close-check job skips some closes, want a close as not planned to rejudge the parent too")
			}
		}},
	}.run(t)
}

func Test0177_3(t *testing.T) {
	cases{
		{"an issue opened with a label, which GitHub sends as two events", func(t *testing.T) {
			t.Parallel()
			const opened = "2026-01-02T03:04:05Z"
			var ran []string
			for _, action := range []string{"opened", "labeled"} {
				event := routerEvent("issues", action, map[string]string{"issue.created_at": opened, "issue.updated_at": opened})
				routerHears(t, event)
				for _, job := range routerJobs(t) {
					if routerHolds(t, job.cond, event) {
						ran = append(ran, job.name)
					}
				}
			}
			if !slices.Equal(ran, []string{"issue-check"}) {
				t.Errorf("an issue opened with a label ran %q, want one issue-check", ran)
			}
		}},
	}.run(t)
}

// Paths of the router and of this repo's caller, which runs it from this commit.
const (
	routerWorkflow = "../../.github/workflows/router.yml"
	routerCaller   = "../../.github/workflows/fitness-router.yml"
)

// routerJob is one job of the router: its name, `if:` expression and text.
type routerJob struct{ name, cond, text string }

// routerJobStart finds each job's first line under jobs.
var routerJobStart = regexp.MustCompile(`(?m)^  ([\w-]+):\n`)

// routerJobs reads the router's jobs in file order. A job with no one-line
// `if:` fails, since it would run on every event.
func routerJobs(t *testing.T) []routerJob {
	t.Helper()
	raw, err := os.ReadFile(routerWorkflow)
	mustDo(t, err)
	_, body, ok := strings.Cut(string(raw), "\njobs:\n")
	if !ok {
		t.Fatalf("%s has no jobs", routerWorkflow)
	}
	starts := routerJobStart.FindAllStringSubmatchIndex(body, -1)
	var jobs []routerJob
	for i, s := range starts {
		end := len(body)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		job := routerJob{name: body[s[2]:s[3]], text: body[s[0]:end]}
		_, cond, found := strings.Cut(job.text, "\n    if: ")
		if !found {
			t.Fatalf("router job %s has no if, so it runs on every event", job.name)
		}
		job.cond, _, _ = strings.Cut(cond, "\n")
		jobs = append(jobs, job)
	}
	return jobs
}

// routerEvent is an event GitHub sends this repo, with fields keyed by path
// under github.event. Any field not given reads as null.
func routerEvent(name, action string, fields map[string]string) map[string]string {
	event := map[string]string{"event_name": name, "action": action}
	for k, v := range fields {
		event[k] = v
	}
	return event
}

// routerReview is a submitted review in state on a PR from a branch of repo.
func routerReview(state, repo string) map[string]string {
	return routerEvent("pull_request_review", "submitted", map[string]string{
		"review.state": state, "pull_request.head.repo.full_name": repo, "pull_request.base.ref": "main", "repository.default_branch": "main",
	})
}

// routerDismissal is a dismissed approval of a PR from a branch of repo.
func routerDismissal(repo string) map[string]string {
	event := routerReview("dismissed", repo)
	event["action"] = "dismissed"
	return event
}

// routerReviewComment is action on a review comment, on a PR from a branch of
// repo.
func routerReviewComment(action, repo string) map[string]string {
	return routerEvent("pull_request_review_comment", action, map[string]string{"pull_request.head.repo.full_name": repo})
}

// routerPull is a pull_request event for action on a PR into base from a
// branch of repo. A person opened it unless fields say otherwise.
func routerPull(action, base, repo string, fields map[string]string) map[string]string {
	event := routerEvent("pull_request", action, map[string]string{
		"pull_request.head.repo.full_name": repo, "pull_request.base.ref": base, "repository.default_branch": "main", "pull_request.user.login": "dev",
	})
	for k, v := range fields {
		event[k] = v
	}
	return event
}

// routerHears fails unless the caller calls the router on the event, so the
// test starts it only on events GitHub would send it.
func routerHears(t *testing.T, event map[string]string) {
	t.Helper()
	raw, err := os.ReadFile(routerCaller)
	mustDo(t, err)
	caller := string(raw)
	if !strings.Contains(caller, "    uses: ./.github/workflows/router.yml\n") {
		t.Fatalf("%s does not call the router from this commit", routerCaller)
	}
	if !routerSubscribes(caller, event["event_name"], event["action"]) {
		t.Fatalf("%s does not hear %s %s", routerCaller, event["event_name"], event["action"])
	}
}

// routerSubscribes reports whether the caller's triggers list the event and
// its action. A dispatch has no action.
func routerSubscribes(caller, name, action string) bool {
	if name == "workflow_dispatch" {
		return strings.Contains(caller, "\n  workflow_dispatch:\n")
	}
	m := regexp.MustCompile(`(?m)^  ` + name + `:\n(?:    workflows: .*\n)?    types: \[([^\]]*)\]`).FindStringSubmatch(caller)
	return m != nil && slices.Contains(strings.Split(m[1], ", "), action)
}

// routerField finds each field an expression reads from the event or run.
var routerField = regexp.MustCompile(`github\.(event\.)?[\w.]+`)

// routerHolds evaluates a job's condition for event as Actions does, a
// missing field reading as null. The run goes on, and each job it needs passes.
func routerHolds(t *testing.T, cond string, event map[string]string) bool {
	t.Helper()
	cond = strings.ReplaceAll(cond, "github.event_name", "github.event.event_name")
	cond = strings.ReplaceAll(cond, "!cancelled()", `"running"`)
	cond = regexp.MustCompile(`needs\.[\w-]+\.result`).ReplaceAllString(cond, `"success"`)
	cond = routerField.ReplaceAllStringFunc(cond, func(ref string) string {
		if ref == "github.repository" {
			return `"` + repoPR + `"`
		}
		path, ok := strings.CutPrefix(ref, "github.event.")
		if !ok {
			t.Fatalf("a router job reads %s, which the test does not model", ref)
		}
		return `"` + event[path] + `"`
	})
	if strings.ContainsAny(cond, "${}") || strings.Contains(cond, "inputs.") {
		t.Fatalf("a router job's condition reads something the test does not model: %q", cond)
	}
	return exec.Command("bash", "-c", "[[ "+cond+" ]]").Run() == nil
}
