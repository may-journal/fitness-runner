package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/actions"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

func init() {
	register("pr-status", "Write the event's PR status, read from GitHub alone, on its status page and in one comment.", nil, prStatus)
}

// statusPage is the artifact that holds a PR's status.
const statusPage = "status"

// statusEvent is the part of an event that says which PR it is about.
type statusEvent struct {
	// Before is the head a push replaced.
	Before      string
	PullRequest openPull `json:"pull_request"`
	// WorkflowRun is the run that just ended. GitHub lists no PR on a fork's
	// run, so its head finds the PR.
	WorkflowRun struct {
		Branch string `json:"head_branch"`
		SHA    string `json:"head_sha"`
		Head   struct {
			FullName string `json:"full_name"`
			Owner    struct{ Login string }
		} `json:"head_repository"`
	} `json:"workflow_run"`
}

// prStatus writes the status of the event's PR. A failure only warns, since
// nobody can fix one from the PR.
func prStatus(actions.Step, []string) error {
	pr, err := statusPR()
	if err == nil && pr.number == 0 {
		actions.Notice("The event belongs to no single open pull request, so no status is written.")
		return nil
	}
	if err == nil {
		err = writeStatus(pr)
	}
	if err != nil {
		actions.Warning("The PR status is not up to date: " + err.Error())
	}
	return nil
}

// eventPull is the PR an event is about, whose head was the commit head. A
// push made it so, and replaced the commit before.
type eventPull struct {
	number       int
	head, before string
}

// writeStatus reads pr from GitHub and writes its status in both places.
func writeStatus(pr eventPull) error {
	s, err := readStatus(pr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	text := s.text()
	fmt.Println(text)
	page := prartifact.Document{Name: statusPage, Body: text, Commit: s.HeadRefOid}
	_, err = prartifact.PublishWithComment(ctx, prartifact.PR{Repo: env("GITHUB_REPOSITORY"), Number: pr.number}, page)
	return err
}

// statusPR is the event's PR, whose number is 0 when it has none.
func statusPR() (eventPull, error) {
	var event statusEvent
	raw, err := os.ReadFile(env("GITHUB_EVENT_PATH"))
	if err == nil {
		err = json.Unmarshal(raw, &event)
	}
	if err != nil || env("GITHUB_EVENT_NAME") != "workflow_run" {
		return eventPull{event.PullRequest.Number, event.PullRequest.Head.SHA, event.Before}, err
	}
	number, err := event.runPR()
	return eventPull{number: number, head: event.WorkflowRun.SHA}, err
}

// openPull is one open PR as GitHub lists it.
type openPull struct {
	Number int
	Head   struct {
		SHA  string
		Repo struct {
			FullName string `json:"full_name"`
		}
	}
}

// runPR finds the one open PR whose head is the commit the run judged, or 0.
func (e statusEvent) runPR() (int, error) {
	run := e.WorkflowRun
	if run.Head.FullName == "" {
		return 0, nil
	}
	pulls, err := actions.GhPages[openPull]("api", "--paginate", actions.RepoPath()+"/pulls?state=open&per_page=100&head="+url.QueryEscape(run.Head.Owner.Login+":"+run.Branch))
	pulls = slices.DeleteFunc(pulls, func(p openPull) bool { return p.Head.SHA != run.SHA || p.Head.Repo.FullName != run.Head.FullName })
	if err != nil || len(pulls) != 1 {
		return 0, err
	}
	return pulls[0].Number, nil
}

// status is all of a PR's state its status tells.
type status struct {
	prState
	State, HeadRefOid, BaseRefName string
	checks                         checkCount
	threads                        threadCount
	stack                          stackPeers
}

// statusFields are the fields of a PR view that status reads.
const statusFields = "isDraft,reviewDecision,mergeable,statusCheckRollup,state,headRefOid,baseRefName"

// readStatus reads pr, and a part GitHub does not answer stays unknown. Only a
// PR it will not show as it is now is an error.
func readStatus(pr eventPull) (status, error) {
	number := strconv.Itoa(pr.number)
	s, err := settledStatus(pr, number)
	if err != nil {
		return s, err
	}
	s.checks = countChecks(s.StatusCheckRollup)
	s.threads = readThreads(number)
	s.stack = readPeers(number)
	return s, nil
}

// settledStatus views pr again for some seconds until GitHub shows its new
// head and whether it conflicts. A head that still differs is a newer push,
// unless it is the one this push replaced.
func settledStatus(pr eventPull, number string) (status, error) {
	s, err := viewStatus(number)
	for tries := 0; err == nil && s.unsettled(pr.head) && tries < 5; tries++ {
		time.Sleep(mergeableWait())
		s, err = viewStatus(number)
	}
	if err != nil {
		return s, err
	}
	return s, s.notBefore(pr)
}

// notBefore is an error when GitHub still shows the head pr's push replaced.
func (s status) notBefore(pr eventPull) error {
	if s.HeadRefOid != pr.before {
		return nil
	}
	return fmt.Errorf("GitHub still shows #%d at %.7s, the commit before this push", pr.number, pr.before)
}

// unsettled reports whether GitHub may still show the PR as it was before head,
// or still works out if it conflicts.
func (s status) unsettled(head string) bool {
	return head != "" && s.HeadRefOid != head || s.State == "OPEN" && s.Mergeable == "UNKNOWN"
}

// mergeableWait is the time between two reads of a PR that is not settled.
func mergeableWait() time.Duration {
	wait, err := time.ParseDuration(env("FITNESS_MERGEABLE_WAIT"))
	if err != nil {
		return 3 * time.Second
	}
	return wait
}

// viewStatus reads PR number's view.
func viewStatus(number string) (status, error) {
	var s status
	answer, err := actions.GhAnswer("GitHub refused to show #"+number, "pr", "view", number, "--repo", env("GITHUB_REPOSITORY"), "--json", statusFields)
	if err == nil {
		err = json.Unmarshal([]byte(answer), &s)
	}
	return s, err
}

// checkCount is how a PR's newest checks ended.
type checkCount struct {
	passed, running, cancelled int
	failed                     []check
}

// countChecks counts the newest run of each check that judges the commit. The
// router's own jobs look after the PR, so only its suite counts.
func countChecks(rollup []check) checkCount {
	var count checkCount
	judging := slices.DeleteFunc(slices.Clone(rollup), func(c check) bool {
		return c.Conclusion == "SKIPPED" || c.WorkflowName == env("GITHUB_WORKFLOW") && !strings.Contains(c.Name, suiteJob)
	})
	for _, c := range newest(judging, nil) {
		switch {
		case running(c):
			count.running++
		case c.Conclusion == "CANCELLED", c.Conclusion == "STALE":
			count.cancelled++
		case failing(c):
			count.failed = append(count.failed, c)
		default:
			count.passed++
		}
	}
	slices.SortFunc(count.failed, func(a, b check) int { return strings.Compare(a.title(), b.title()) })
	return count
}

// suiteJob is the router's job that runs the suite.
const suiteJob = "org-fitness"

// title names a check by its workflow and job, or a commit status by itself.
func (c check) title() string {
	if c.Context != "" {
		return c.Context
	}
	return c.WorkflowName + " / " + c.Name
}

// threadCount is how many review threads a PR has. It is unknown until known.
type threadCount struct {
	known         bool
	total, solved int
}

// threadsQuery reads whether each review thread of a PR is resolved.
const threadsQuery = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { reviewThreads(first: 100, after: $endCursor) { nodes { isResolved } pageInfo { hasNextPage endCursor } } } } }`

// readThreads counts PR number's review threads.
func readThreads(number string) threadCount {
	owner, name, _ := strings.Cut(env("GITHUB_REPOSITORY"), "/")
	answer, err := actions.GhAnswer("GitHub refused to list the review threads of #"+number, "api", "graphql", "--paginate",
		"-f", "query="+threadsQuery, "-f", "owner="+owner, "-f", "name="+name, "-F", "number="+number,
		"--jq", ".data.repository.pullRequest.reviewThreads.nodes[].isResolved")
	if err != nil {
		return threadCount{}
	}
	count := threadCount{known: true}
	for _, solved := range strings.Fields(answer) {
		count.total++
		if solved == "true" {
			count.solved++
		}
	}
	return count
}

// stackPeers are the other open PRs of a PR's native stack.
type stackPeers struct {
	known  bool
	others []string
}

// readPeers lists the open PRs PR number is stacked with. A repo without
// native stacks answers 404, so its PRs have none.
func readPeers(number string) stackPeers {
	stack, err := stackHolding(number)
	if err != nil {
		return stackPeers{known: strings.Contains(err.Error(), "HTTP 404")}
	}
	if stack == "" {
		return stackPeers{known: true}
	}
	s, err := readStack(stack)
	if err != nil {
		return stackPeers{}
	}
	others := slices.DeleteFunc(s.members, func(member string) bool { return member == number })
	slices.Sort(others)
	return stackPeers{known: true, others: others}
}
