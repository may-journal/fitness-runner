package metadata

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
)

// CommentChecks judge one issue or PR comment: its own structure, then the
// prose and markdown checks every Plan and PR body gets.
var CommentChecks = append([]string{"comment-structure"}, docChecks...)

// defaultSweepDays is how far back a manual comment-check run looks, unless
// FITNESS_SWEEP_DAYS says otherwise.
const defaultSweepDays = 7

// eventComment is the comment an issue_comment or
// pull_request_review_comment event carries.
type eventComment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	URL       string `json:"html_url"`
	InReplyTo int64  `json:"in_reply_to_id"`
	CreatedAt string `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

// commentTargets is the event's comment, or every recent comment on
// workflow_dispatch, minus the ones comment-check leaves alone.
func commentTargets(ev ghEvent, gh aftereffect.Client, _ blobChecker) ([]target, error) {
	all, err := eventComments(ev, gh)
	if err != nil {
		return nil, err
	}
	ignored := ignoredAuthors()
	var judged []target
	for _, t := range all {
		if why := skipReason(t, ignored); why != "" {
			fmt.Printf("Skipped %s: %s.\n", t.Comment.URL, why)
			continue
		}
		t.Private = ev.Repository.Private
		judged = append(judged, t)
	}
	return judged, nil
}

// eventComments reads the comments the event names, plus those a burst's
// cancelled runs never judged.
func eventComments(ev ghEvent, gh aftereffect.Client) ([]target, error) {
	if ev.name == "workflow_dispatch" {
		return gh.RecentComments(sweepDays())
	}
	own, err := ownComments(ev, gh)
	if err != nil {
		return nil, err
	}
	return withBurst(ev, gh, own), nil
}

// ownComments reads the submitted review's comments, or the event's one.
func ownComments(ev ghEvent, gh aftereffect.Client) ([]target, error) {
	if ev.name == "pull_request_review" {
		return reviewComments(ev, gh)
	}
	return oneComment(ev)
}

// withBurst adds each comment on the event's issue or PR that a cancelled run
// of this workflow never judged. It runs only where the caller keeps one run
// per thread, and a failed read of the run history keeps own alone.
func withBurst(ev ghEvent, gh aftereffect.Client, own []target) []target {
	runID, thread := os.Getenv("GITHUB_RUN_ID"), ev.thread()
	if os.Getenv("FITNESS_ONE_RUN_PER_THREAD") != "true" || runID == "" || thread == nil {
		return own
	}
	burst, err := burstComments(gh, runID, thread, ev.PullRequest != nil)
	if err != nil {
		fmt.Printf("Judged only this event's comments, since the run history could not be read: %v.\n", err)
		return own
	}
	return addNew(own, burst)
}

// thread is the issue or PR the event's comments sit on, or nil.
func (ev ghEvent) thread() *target {
	if ev.Issue != nil {
		return ev.Issue
	}
	return ev.PullRequest
}

// burstComments lists thread's comments changed since its burst began, less a
// minute of slack, finding its runs by their name Comment check #<number>.
func burstComments(gh aftereffect.Client, runID string, thread *target, pull bool) ([]target, error) {
	since, err := gh.BurstStart(runID, "Comment check #"+strconv.Itoa(thread.Number))
	if err != nil || since.IsZero() {
		return nil, err
	}
	since = since.Add(-time.Minute)
	return gh.ThreadComments(thread.Number, pull || thread.PullLinks != nil, since)
}

// addNew appends to own each of more whose comment own lacks.
func addNew(own, more []target) []target {
	for _, t := range more {
		if !slices.ContainsFunc(own, func(o target) bool { return o.Comment.ID == t.Comment.ID }) {
			own = append(own, t)
		}
	}
	return own
}

// reviewComments reads every inline comment of the submitted review, so
// one run judges the whole review.
func reviewComments(ev ghEvent, gh aftereffect.Client) ([]target, error) {
	if ev.Review == nil || ev.PullRequest == nil {
		return nil, fmt.Errorf("no review in the %q event", ev.name)
	}
	return gh.ReviewComments(ev.PullRequest.Number, ev.Review.ID)
}

// oneComment is the single comment an issue_comment or
// pull_request_review_comment event carries.
func oneComment(ev ghEvent) ([]target, error) {
	parent := ev.Issue
	if ev.name == "pull_request_review_comment" {
		parent = ev.PullRequest
	}
	if ev.Comment == nil || parent == nil {
		return nil, fmt.Errorf("no comment in the %q event", ev.name)
	}
	c := ev.Comment
	return []target{aftereffect.CommentTarget(parent.Number, c.Body, aftereffect.Comment{
		ID: c.ID, Author: c.User.Login, URL: c.URL, Review: parent == ev.PullRequest, Root: c.InReplyTo, CreatedAt: c.CreatedAt,
	})}, nil
}

// KnownBots are the org's automation accounts, whose comments no one can fix;
// the comment-check workflows repeat this list, so change both.
var KnownBots = []string{"github-actions[bot]", "may-journal-automation[bot]", "release-please[bot]", "dependabot[bot]"}

// skipReason says why comment-check leaves t alone, or "" to judge it. Fitness
// posts as aftereffect.BotLogin, which is always ignored; a marker from anyone else is judged.
func skipReason(t target, ignored []string) string {
	if slices.Contains(ignored, t.Comment.Author) {
		return "its author is a known bot"
	}
	if statusComment(t) {
		return "it is the PR's status comment"
	}
	return ""
}

// ignoredAuthors is FITNESS_COMMENT_IGNORE_AUTHORS split on commas, or
// KnownBots when it names none, plus the login fitness itself posts as.
func ignoredAuthors() []string {
	out := []string{aftereffect.BotLogin()}
	for _, a := range strings.Split(os.Getenv("FITNESS_COMMENT_IGNORE_AUTHORS"), ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	if len(out) == 1 {
		out = append(out, KnownBots...)
	}
	return out
}

// sweepDays is FITNESS_SWEEP_DAYS when it is a positive number.
func sweepDays() int {
	if n, err := strconv.Atoi(os.Getenv("FITNESS_SWEEP_DAYS")); err == nil && n > 0 {
		return n
	}
	return defaultSweepDays
}
