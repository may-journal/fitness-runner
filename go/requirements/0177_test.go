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
				{"a labeled issue", routerEvent("issues", "labeled", nil), []string{"issue-check"}},
				{"a reopened issue", routerEvent("issues", "reopened", nil), []string{"issue-check"}},
				{"a closed issue, which also rejudges its Epic", routerEvent("issues", "closed", nil), []string{"issue-check", "close-check"}},
				{"a new comment", routerEvent("issue_comment", "created", nil), []string{"comment-check"}},
				{"an edited comment", routerEvent("issue_comment", "edited", nil), []string{"comment-check"}},
				{"an edited review comment", routerEvent("pull_request_review_comment", "edited", nil), []string{"comment-check"}},
				{"a comment review", routerReview("commented", repoPR), []string{"comment-check"}},
				{"an approval, which also merges a native stack", routerReview("approved", repoPR), []string{"comment-check", "auto-merge"}},
				{"an approval of a fork's PR", routerReview("approved", "someone/example"), []string{"comment-check"}},
				{"a review requesting changes", routerReview("changes_requested", repoPR), []string{"comment-check"}},
				{"a draft marked ready", routerPull("ready_for_review", "main", repoPR, nil), []string{"auto-merge"}},
				{"a fork's draft marked ready", routerPull("ready_for_review", "main", "someone/example", nil), nil},
				{"a PR GitHub moved onto main", routerPull("edited", "main", repoPR, map[string]string{"changes.base": "photos-grid"}), []string{"auto-merge"}},
				{"a stacked PR moved onto another branch", routerPull("edited", "photos-list", repoPR, map[string]string{"changes.base": "photos-grid"}), []string{"org-fitness"}},
				{"a PR whose body changed", routerPull("edited", "main", repoPR, nil), nil},
				{"a push to a PR into main", routerPull("synchronize", "main", repoPR, nil), nil},
				{"a push to a stacked PR", routerPull("synchronize", "photos-grid", repoPR, nil), []string{"org-fitness"}},
				{"an edit to a stacked PR", routerPull("edited", "photos-grid", repoPR, nil), []string{"org-fitness"}},
				{"a new Dependabot PR", routerPull("opened", "main", repoPR, map[string]string{"pull_request.user.login": "dependabot[bot]"}), []string{"dependabot-pr", "dependabot-approve"}},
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
		{"a router run on an issue event that passed", func(t *testing.T) {
			t.Parallel()
			run := map[string]string{"event_name": "workflow_run", "workflow_run.event": "issues", "workflow_run.conclusion": "success", "action": "completed",
				"pull_request.state": "", "pull_request.draft": "", "pull_request.auto_merge": ""}
			if runsAutoMerge(t, run) {
				t.Error("a passed router run on an issue event runs the Auto-merge job, want it skipped")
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
	m := regexp.MustCompile(`(?m)^  ` + name + `:\n    types: \[([^\]]*)\]`).FindStringSubmatch(caller)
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
