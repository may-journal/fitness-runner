package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// evalScores names the one artifact publish keeps on a pull request.
const evalScores = "eval-scores"

// fullCommit matches the full ID of a commit, the only form GitHub ties an
// artifact to.
var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// publish rolls up the score files and shows the result on --pr, tied to
// --commit. A rollup names no repo or PR, so the page holds no private one.
func publish(o options) error {
	if !fullCommit.MatchString(o.commit) {
		return errors.New("publish needs --commit=<full commit ID>, the commit whose fitness build was scored")
	}
	pr, err := prartifact.ParsePR(o.pr, o.repo)
	if err != nil {
		return fmt.Errorf("publish needs --pr=<pull request link>: %w", err)
	}
	total, err := sumScores(o.args)
	if err != nil {
		return err
	}
	link, err := prartifact.PublishOrComment(context.Background(), pr, prartifact.Document{Name: evalScores, Body: total.markdown(o.commit), Commit: o.commit})
	if link != "" {
		fmt.Println(link)
	}
	return err
}

// markdown is the rollup as a page: the totals, then a row per check that
// failed on any causing PR.
func (r rollupFile) markdown(commit string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Eval scores\n\nFitness %s at `%s`, scored on %d bug sets of verified past bugs.\n\n", r.Fitness, commit, r.Sets)
	fmt.Fprintf(&b, "| Result | Bugs |\n| --- | --- |\n| Scored | %d |\n| Caught by a check | %d |\n| Caught by the fix's tests | %d |\n| Not scored | %d |\n", r.Bugs, r.Caught, r.TestsCaught, r.NotScored)
	b.WriteString("\n| Check | Caught | Failed |\n| --- | --- | --- |\n")
	for _, c := range r.Checks {
		if c.Failed > 0 {
			fmt.Fprintf(&b, "| %s | %d | %d |\n", c.Check, c.Caught, c.Failed)
		}
	}
	return b.String()
}
