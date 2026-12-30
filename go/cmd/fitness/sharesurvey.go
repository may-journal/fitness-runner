package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/sharing"
	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// shareHelp is what `fitness share --help` prints.
const shareHelp = `Offers one of this repo's own checks to every repo.

  fitness share           Lists this repo's own checks, and sends nothing
  fitness share <check>   Shows what it would send, and asks before it sends

Options
  --dry-run        Shows what it would send, and stops there
  --yes            Sends without asking
  --try=<folder>   Also tries the checks on another repo on this machine
  --json           Prints the list for a script, with every detail

Example
  fitness share no-todo --dry-run

It sends only through your own fork, which the config on your main branch names.
To set one up, or to rewrite a check in Go, read
https://pkg.go.dev/github.com/may-journal/fitness-runner/go/check#hdr-Share_a_check
`

// headings says what each state means to the author.
var headings = map[sharing.State]string{
	sharing.Ready:  "Ready to share",
	sharing.Port:   "Needs a Go rewrite first",
	sharing.Shared: "Already shared, so delete your copy",
	sharing.Own:    "Proves a requirement of this repo, so it stays here",
}

// surveyed is one of the repo's own checks, as `fitness share --json` gives it.
type surveyed struct {
	Name string `json:"name"`
	// Summary is the first sentence of the check's README.
	Summary string `json:"summary"`
	// State is what sharing the check takes.
	State sharing.State `json:"state"`
	// Path is the check's folder, or its program when it has none.
	Path string `json:"path"`
	// Similar are the shared checks that read most like it.
	Similar []sharing.Match `json:"similar"`
	// Settings are the paths and settings the check takes from this repo.
	Settings []string `json:"settings"`
	// Copies are the tried repos' checks that hold much of its code.
	Copies []sharing.Match `json:"copies"`
	// Tried is what the check found in each tried repo.
	Tried []tried `json:"tried"`
}

// survey lists each local check under what sharing it takes, and posts
// nothing.
func (s *sharer) survey() error {
	if len(localBins) == 0 {
		return fmt.Errorf("this repo has no check of its own; write one in %s/<name>/, as `fitness docs local-checks` shows", repocheck.Folder)
	}
	var found []surveyed
	for _, state := range sharing.States {
		for _, name := range localByState()[state] {
			one, err := s.surveyOf(localBins[name], state)
			if err != nil {
				return err
			}
			found = append(found, one)
		}
	}
	return s.printSurvey(found)
}

// localByState groups the local checks by what sharing each takes.
func localByState() map[sharing.State][]string {
	byState := map[sharing.State][]string{}
	for _, name := range localNames() {
		state := sharing.StateOf(localBins[name], allChecks)
		byState[state] = append(byState[state], name)
	}
	return byState
}

// surveyOf is what the survey knows of c. Only a check that may be shared is
// compared and tried.
func (s *sharer) surveyOf(c repocheck.Check, state sharing.State) (surveyed, error) {
	one := surveyed{Name: c.Name, Summary: repocheck.Summary(c), State: state, Path: whereLocal(c),
		Similar: []sharing.Match{}, Settings: []string{}, Copies: []sharing.Match{}, Tried: []tried{}}
	if state == sharing.Shared || state == sharing.Own {
		return one, nil
	}
	copies, err := s.copies(c)
	if err != nil {
		return one, err
	}
	one.Similar, one.Settings = nonNil(s.closest(c)), nonNil(sharing.Settings(c, s.root, s.tracked))
	one.Copies, one.Tried = nonNil(copies), nonNil(s.surveyFindings(c))
	return one, nil
}

// printSurvey prints the checks as JSON, or in plain English.
func (s *sharer) printSurvey(found []surveyed) error {
	if !s.asJSON {
		s.printList(found)
		return nil
	}
	out, err := json.MarshalIndent(found, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(s.out, string(out))
	return nil
}

// printList prints the checks under a heading per state, with a blank line
// between two groups.
func (s *sharer) printList(found []surveyed) {
	width := 0
	for _, one := range found {
		width = max(width, len(one.Name))
	}
	for i, one := range found {
		if i == 0 || one.State != found[i-1].State {
			fmt.Fprintln(s.out, strings.Repeat("\n", min(i, 1))+headings[one.State])
		}
		fmt.Fprintf(s.out, "  %-*s   %s\n", width, one.Name, strings.Join(one.says(), "\n"+strings.Repeat(" ", width+5)))
	}
	fmt.Fprintln(s.out, "\nFor help, run `fitness share --help`")
}

// says is what the survey tells the author of the check, a line each. No line
// ends in a period after a command, so nobody copies one along.
func (one surveyed) says() []string {
	lines := []string{one.Summary}
	switch one.State {
	case sharing.Ready:
		lines = append(lines, "To share it, run `fitness share "+one.Name+"`")
	case sharing.Shared:
		lines = append(lines, "Delete `"+one.Path+"`")
	}
	lines = append(lines, likely(one.Similar)...)
	lines = append(lines, copied(one.Copies)...)
	return append(lines, triedLines(one.Tried)...)
}

// likely is a line for each shared check that is probably the same rule.
func likely(similar []sharing.Match) []string {
	var lines []string
	for _, m := range similar {
		if m.Likely() {
			lines = append(lines, "It looks like `"+m.Name+"`, which every repo already gets")
		}
	}
	return lines
}

// copied is a line for each check that holds much of the same code.
func copied(copies []sharing.Match) []string {
	var lines []string
	for _, m := range copies {
		lines = append(lines, "It has much of the same code as "+m.Name)
	}
	return lines
}

// triedLines is a line for each repo the check was tried on.
func triedLines(results []tried) []string {
	var lines []string
	for _, t := range results {
		lines = append(lines, t.String())
	}
	return lines
}
