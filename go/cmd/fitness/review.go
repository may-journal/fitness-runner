package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/internal/reviewpage"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// reviewUsage is the one form `fitness review` takes.
const reviewUsage = "fitness review publish <PR> [--body-file <file>] [--commit=<sha>]"

// reviewDeadline bounds every GitHub call one publish makes.
const reviewDeadline = time.Minute

// reviewOptions are what `fitness review publish` was asked to publish.
type reviewOptions struct {
	pr               prartifact.PR
	bodyFile, commit string
}

// fullCommit matches a full commit ID, the only form an artifact takes.
var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// runReview handles `fitness review publish`, which keeps a self-review's
// summary on its PR's `review` page, not in a comment. Each finding stays an
// inline review comment, and pr-check fails an agent's PR while one is open.
func runReview(args []string) int {
	o, err := parseReview(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fitness review: %v\nusage: %s\n", err, reviewUsage)
		return 2
	}
	link, err := publishReview(o)
	if err != nil {
		report.Error("fitness review", err)
		return 1
	}
	fmt.Println(link)
	return 0
}

// parseReview reads the words after `fitness review`.
func parseReview(args []string) (reviewOptions, error) {
	var o reviewOptions
	if len(args) == 0 || args[0] != "publish" {
		return o, errors.New("say what to do: publish")
	}
	flags := flag.NewFlagSet("review publish", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.bodyFile, "body-file", "", "")
	flags.StringVar(&o.commit, "commit", "", "")
	words, err := parseWords(flags, args[1:])
	if err == nil {
		o.pr, err = onePR(words)
	}
	return o, cmp.Or(err, o.checkCommit())
}

// checkCommit says when the named commit is no full ID.
func (o reviewOptions) checkCommit() error {
	if o.commit == "" || fullCommit.MatchString(o.commit) {
		return nil
	}
	return fmt.Errorf("--commit takes a full commit ID, not %q", o.commit)
}

// publishReview lists a finding as open until its thread is resolved or the PR's
// author replies last. A last reply starting with "Fixed", or none, makes it
// fixed, and any other makes it answered.
func publishReview(o reviewOptions) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), reviewDeadline)
	defer cancel()
	gh := aftereffect.ReadOnlyClient(ctx, o.pr.Repo)
	review, err := o.summary(ctx, gh)
	if err != nil {
		return "", err
	}
	pull, err := prartifact.Look(ctx, o.pr)
	if err != nil {
		return "", err
	}
	// The review read the commit --commit names, then the page's, then the head.
	review.Commit = cmp.Or(o.commit, review.Commit, pull.Head)
	threads, err := gh.ReviewThreads(o.pr.Number)
	if err != nil {
		return "", fmt.Errorf("reading the review threads on %s: %w", o.pr.URL(), err)
	}
	link, err := prartifact.PublishOrComment(ctx, o.pr, prartifact.Document{
		Name:   reviewpage.Name,
		Body:   reviewpage.Text(o.pr, review, threads),
		Commit: review.Commit,
	})
	if err == nil {
		rerunPRCheck(ctx, "fitness review", o.pr, pull.Head)
	}
	return link, err
}

// summary reads the review from `--body-file`. Without one, the published page's
// summary and commit stay as they are.
func (o reviewOptions) summary(ctx context.Context, gh aftereffect.Client) (reviewpage.Review, error) {
	if o.bodyFile != "" {
		text, err := readPageBody(o.bodyFile)
		return reviewpage.Review{Summary: text}, err
	}
	pull, err := gh.PR(o.pr.Number)
	if err != nil {
		return reviewpage.Review{}, fmt.Errorf("reading %s: %w", o.pr.URL(), err)
	}
	page, err := reviewpage.Published(ctx, o.pr, pull.Author)
	return reviewpage.Parse(page), err
}
