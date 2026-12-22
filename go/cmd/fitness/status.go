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
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/mdx"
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
// claim, progress and ready note there, not in a comment of its own.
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

// publishStatus keeps one text in the `status` artifact on the PR's Artifacts
// tab and in one marked comment, for the phone app. Publishing again replaces
// both, and reruns the PR's failed pr-check.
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
	link, err := prartifact.PublishWithComment(ctx, o.pr, prartifact.Document{
		Name:   statusName,
		Body:   statusHeader(pull, o, time.Now()) + body,
		Commit: pull.Head,
	}, statusNote(pull, o, body))
	if err == nil || strings.HasPrefix(link, o.pr.TabURL()) {
		rerunPRCheck(ctx, "fitness status", o.pr, pull.Head)
	}
	return link, err
}

// quoteMarks matches what sets a line apart as a quote.
var quoteMarks = regexp.MustCompile(`(?m)^[ \t>]+|\r$`)

// holdsTable reports whether text shows a Markdown table, in a quote too.
func holdsTable(text string) bool {
	lines := strings.Split(quoteMarks.ReplaceAllString(mdx.StripCode(text), ""), "\n")
	for i := range len(lines) - 1 {
		if mdx.IsTableHeader(lines[i], lines[i+1]) {
			return true
		}
	}
	return false
}

// readPageBody reads a page's text from file, or from stdin for -. The text
// also shows in a comment, where a table does not fit a phone.
func readPageBody(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if file == "-" {
		raw, err = io.ReadAll(os.Stdin)
	}
	switch {
	case err != nil:
		return "", err
	case strings.TrimSpace(string(raw)) == "":
		return "", fmt.Errorf("%s is empty", file)
	case holdsTable(string(raw)):
		return "", fmt.Errorf("%s holds a table, which a phone cuts off; write a list", file)
	}
	return string(raw), nil
}

// statusHeader opens the page with the head commit, the agent, the state and
// the time.
func statusHeader(pull prartifact.Pull, o statusOptions, now time.Time) string {
	return fmt.Sprintf("| Head commit | Agent | State | Updated |\n| --- | --- | --- | --- |\n| [`%.7s`](https://github.com/%s/commit/%s) | %s | %s | %s |\n\n",
		pull.Head, o.pr.Repo, pull.Head, strings.ReplaceAll(o.agent, "|", `\|`), o.stateOf(pull), now.UTC().Format("2006-01-02 15:04 UTC"))
}

// stateOf is the state o names. A state nobody named is building for a draft,
// and ready for a PR open for review.
func (o statusOptions) stateOf(pull prartifact.Pull) string {
	if o.state == "" && pull.Draft {
		return stateBuilding
	}
	return cmp.Or(o.state, stateReady)
}

// statusNote is the comment beside the page, for the page's link. A heading
// starts body, so the opening adds no paragraph to body's section.
func statusNote(pull prartifact.Pull, o statusOptions, body string) func(link string) string {
	text := fmt.Sprintf("Status by %s: %s at commit [`%.7s`](https://github.com/%s/commit/%s), updated %s.",
		o.agent, o.stateOf(pull), pull.Head, o.pr.Repo, pull.Head, time.Now().UTC().Format("2006-01-02 15:04 UTC"))
	return func(link string) string {
		if link != "" {
			text += " The same text is on this PR's Artifacts tab, as its [status page](" + link + ")."
		}
		return text + "\n\n## Status\n\n" + strings.TrimSpace(body)
	}
}
