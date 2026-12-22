package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// statusName is the artifact that holds a PR's status page.
const statusName = "status"

// The states `--state` takes: claimed, building or ready.
const (
	stateClaimed  = "claimed"
	stateBuilding = "building"
	stateReady    = "ready"
)

// statusUsage is the one form `fitness status` takes.
const statusUsage = "fitness status publish <PR> --body-file <file> [--state=<state>] [--agent=<name>]"

// statusDeadline bounds every GitHub call one publish makes.
const statusDeadline = time.Minute

// statusOptions are what `fitness status publish` was asked to publish.
type statusOptions struct {
	pr                     prartifact.PR
	bodyFile, state, agent string
}

// runStatus handles `fitness status publish <PR> --body-file <file>`. Put each
// claim, progress and ready note on that page, not in a comment.
func runStatus(args []string) int {
	o, err := parseStatus(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fitness status: %v\nusage: %s\n", err, statusUsage)
		return 2
	}
	link, err := publishStatus(o)
	if err != nil {
		report.Error("fitness status", err)
		return 1
	}
	fmt.Println(link)
	return 0
}

// parseStatus reads the words after `fitness status`, whose flags may come
// before or after the PR.
func parseStatus(args []string) (statusOptions, error) {
	var o statusOptions
	if len(args) == 0 || args[0] != "publish" {
		return o, errors.New("say what to do: publish")
	}
	flags := flag.NewFlagSet("status publish", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.bodyFile, "body-file", "", "")
	flags.StringVar(&o.state, "state", "", "")
	flags.StringVar(&o.agent, "agent", "", "")
	words, err := parseWords(flags, args[1:])
	if err != nil {
		return o, err
	}
	if o.pr, err = onePR(words); err != nil {
		return o, err
	}
	return o, o.check()
}

// onePR reads words as the one PR a command takes, a number being one in the
// folder's repo.
func onePR(words []string) (prartifact.PR, error) {
	if len(words) != 1 {
		return prartifact.PR{}, errors.New("name one PR, by number or link")
	}
	return prartifact.ParsePR(words[0], gitx.OriginSlug("."))
}

// parseWords parses args, whose flags may stand before or after its plain
// words, and returns the words in order.
func parseWords(flags *flag.FlagSet, args []string) ([]string, error) {
	var words []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		if args = flags.Args(); len(args) > 0 {
			words, args = append(words, args[0]), args[1:]
		}
	}
	return words, nil
}

// check says what the options lack, and fills in the agent when Claude Code
// runs the command.
func (o *statusOptions) check() error {
	if os.Getenv("CLAUDECODE") != "" {
		o.agent = cmp.Or(o.agent, "Claude")
	}
	switch {
	case o.bodyFile == "":
		return errors.New("name the page's file with --body-file, or - for stdin")
	case o.agent == "":
		return errors.New("name yourself with --agent")
	case !slices.Contains([]string{"", stateClaimed, stateBuilding, stateReady}, o.state):
		return fmt.Errorf("--state is claimed, building or ready, not %q", o.state)
	}
	return nil
}

// publishStatus publishes the `status` artifact on the PR's Artifacts tab, or
// edits one marked comment where GitHub refuses artifacts. Publishing again
// replaces the page and reruns the PR's failed pr-check.
func publishStatus(o statusOptions) (string, error) {
	body, err := readPageBody(o.bodyFile)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), statusDeadline)
	defer cancel()
	pull, err := prartifact.Look(ctx, o.pr)
	if err != nil {
		return "", err
	}
	link, err := prartifact.PublishOrComment(ctx, o.pr, prartifact.Document{
		Name:   statusName,
		Body:   statusHeader(pull, o, time.Now()) + body,
		Commit: pull.Head,
	})
	if err == nil {
		rerunPRCheck(ctx, o.pr, pull.Head)
	}
	return link, err
}

// readPageBody reads a page's text from file, or from stdin for -.
func readPageBody(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if file == "-" {
		raw, err = io.ReadAll(os.Stdin)
	}
	if err == nil && strings.TrimSpace(string(raw)) == "" {
		err = fmt.Errorf("%s is empty", file)
	}
	return string(raw), err
}

// statusHeader opens the page with the head commit, the agent, the state and
// the time. A state nobody named is building for a draft, and ready for a PR
// open for review.
func statusHeader(pull prartifact.Pull, o statusOptions, now time.Time) string {
	state := o.state
	if state == "" {
		state = stateReady
		if pull.Draft {
			state = stateBuilding
		}
	}
	return fmt.Sprintf("| Head commit | Agent | State | Updated |\n| --- | --- | --- | --- |\n| [`%.7s`](https://github.com/%s/commit/%s) | %s | %s | %s |\n\n",
		pull.Head, o.pr.Repo, pull.Head, strings.ReplaceAll(o.agent, "|", `\|`), state, now.UTC().Format("2006-01-02 15:04 UTC"))
}
