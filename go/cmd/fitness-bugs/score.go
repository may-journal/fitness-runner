package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// scoreVersion is the score format's version; a change that breaks readers
// raises it.
const scoreVersion = 1

// scoreFile is the result file score writes to --out.
// Each entry of its arrays sits on a line of its own.
type scoreFile struct {
	Version int `json:"version"`
	// Fitness is --label, else sha256: and the start of the binary's hash.
	Fitness string `json:"fitness"`
	// Generated is when the score ran, in UTC.
	Generated string `json:"generated"`
	// Bugs counts the verified pairs scored.
	Bugs int `json:"bugs"`
	// Caught counts those at least one check caught.
	Caught int `json:"caught"`
	// TestsCaught counts those whose fix tests failed at the cause.
	TestsCaught int `json:"testsCaught"`
	// NotScored counts those fitness, git or a test could not run on.
	NotScored int `json:"notScored"`
	// Checks holds one entry per check that ran on any cause, most caught first, then by name.
	Checks []checkScore `json:"checks"`
	// Results holds one entry per verified pair, in the set's order.
	Results []bugResult `json:"results"`
}

// checkScore is one check's score over the set.
type checkScore struct {
	Check string `json:"check"`
	// Caught counts the bugs it caught.
	Caught int `json:"caught"`
	// Failed counts the causing PRs it failed on, including failures already there.
	Failed int `json:"failed"`
	// Fixes lists the fix PRs of the bugs it caught.
	Fixes []int `json:"fixes"`
}

// bugResult is what one verified pair scored.
type bugResult struct {
	Fix   int `json:"fix"`
	Cause int `json:"cause"`
	// Failed lists the checks that failed at the cause.
	Failed []string `json:"failed"`
	// Caught lists those that passed at the cause's parent.
	Caught []string `json:"caught"`
	// FixTests is what the fix's tests did at the cause: none, skipped, pass, fail, broken, build-error or timeout.
	// Fail means they catch the bug; broken means they fail at the fix too.
	FixTests string `json:"fixTests"`
	// Error is the last line fitness, git or a test printed when the pair could not be scored, which leaves the rest empty.
	Error string `json:"error,omitempty"`
}

// fitnessReport is the part of `fitness --format=json` score reads.
type fitnessReport struct {
	Checks []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"checks"`
}

// score runs fitness and the fix's tests on each verified causing PR and
// writes the result per check.
func score(o options) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	o.ctx = ctx
	set, label, err := scoreInputs(o)
	if err != nil {
		return err
	}
	result := scoreFile{Version: scoreVersion, Fitness: label, Generated: time.Now().UTC().Format(time.RFC3339)}
	result.scoreAll(o, set)
	if ctx.Err() != nil {
		return errors.New("interrupted: wrote no score and removed its work trees")
	}
	if err := writeListed(o.out, result); err != nil {
		return err
	}
	fmt.Printf("%d bugs: checks caught %d, fix tests caught %d, %d not scored. Wrote %s\n", result.Bugs, result.Caught, result.TestsCaught, result.NotScored, o.out)
	return nil
}

// scoreInputs reads the bug set and names the fitness build, once score has
// a file to write.
func scoreInputs(o options) (bugSet, string, error) {
	if o.out == "" {
		return bugSet{}, "", errors.New("score needs --out=<file>, the result file to write")
	}
	set, err := readSet(o.set)
	if err != nil {
		return set, "", err
	}
	label, err := fitnessLabel(o)
	return set, label, err
}

// scoreAll scores each verified pair into s, --jobs at a time.
func (s *scoreFile) scoreAll(o options, set bugSet) {
	verified := slices.DeleteFunc(slices.Clone(set.Bugs), func(b bug) bool { return b.Status != statusVerified })
	scored := make([]scoredPair, len(verified))
	slots := make(chan struct{}, max(o.jobs, 1))
	var wg sync.WaitGroup
	for i, b := range verified {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			scored[i] = scorePair(o, b)
		})
	}
	wg.Wait()
	checks := map[string]*checkScore{}
	for _, p := range scored {
		s.count(p.result)
		if p.result.Error == "" {
			tally(checks, p.result, p.ran)
		}
	}
	s.Checks = sorted(checks)
}

// scoredPair is one pair's result and the checks that ran on it.
type scoredPair struct {
	result bugResult
	ran    []string
}

// scorePair scores one pair. A pair fitness or git cannot judge keeps why
// in its result.
func scorePair(o options, b bug) scoredPair {
	fmt.Fprintf(os.Stderr, "scoring #%d, caused by #%d\n", b.Fix, b.Cause)
	r, ran, err := scoreBug(o, b)
	if err != nil {
		r.Error, r.Failed, r.Caught = reason(err), []string{}, []string{}
		fmt.Fprintf(os.Stderr, "fix #%d: %v\n", b.Fix, err)
	}
	return scoredPair{r, ran}
}

// count adds one pair's result to the totals.
func (s *scoreFile) count(r bugResult) {
	s.Results = append(s.Results, r)
	if r.Error != "" {
		s.NotScored++
		return
	}
	s.Bugs++
	s.Caught += min(len(r.Caught), 1)
	if r.FixTests == testFail {
		s.TestsCaught++
	}
}

// tally adds one pair's result to each check that ran on it.
func tally(checks map[string]*checkScore, r bugResult, ran []string) {
	for _, name := range ran {
		if checks[name] == nil {
			checks[name] = &checkScore{Check: name, Fixes: []int{}}
		}
	}
	for _, name := range r.Failed {
		checks[name].Failed++
	}
	for _, name := range r.Caught {
		checks[name].Caught++
		checks[name].Fixes = append(checks[name].Fixes, r.Fix)
	}
}

// sorted lists the checks, most caught first, then by name.
func sorted(checks map[string]*checkScore) []checkScore {
	return mostCaught(checks, func(c checkScore) (int, string) { return c.Caught, c.Check })
}

// mostCaught lists the map's checks, most caught first, then by name. key
// gives a check's caught count and name.
func mostCaught[T any](checks map[string]*T, key func(T) (int, string)) []T {
	list := []T{}
	for _, c := range checks {
		list = append(list, *c)
	}
	sort.Slice(list, func(i, j int) bool {
		ci, ni := key(list[i])
		cj, nj := key(list[j])
		return ci > cj || ci == cj && ni < nj
	})
	return list
}

// fitnessLabel names the scored fitness: --label, or the binary's hash.
func fitnessLabel(o options) (string, error) {
	if o.label != "" {
		return o.label, nil
	}
	path, err := exec.LookPath(o.fitness)
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))[:12], err
}

// scoreBug runs fitness on the cause's changed files, at the cause and at
// its parent, then the fix's tests. A check caught the bug when it fails
// only at the cause.
func scoreBug(o options, b bug) (bugResult, []string, error) {
	r := bugResult{Fix: b.Fix, Cause: b.Cause, Failed: []string{}, Caught: []string{}}
	files, err := changedFiles(o.root, b.CauseCommit)
	if err != nil {
		return r, nil, err
	}
	failed, ran, err := fitnessFails(o, b.CauseCommit, files)
	if err != nil {
		return r, nil, err
	}
	before, _, err := fitnessFails(o, b.CauseCommit+"^", existing(o.root, b.CauseCommit+"^", files))
	if err != nil {
		return r, nil, err
	}
	r.Failed, r.Caught = failed, without(failed, before)
	r.FixTests, err = fixTests(o, b)
	return r, ran, err
}

// fitnessFails runs fitness on files at rev and returns the checks that
// failed and every check that ran.
func fitnessFails(o options, rev string, files []string) (failed, ran []string, err error) {
	if len(files) == 0 {
		return []string{}, []string{}, nil
	}
	tree, done, err := checkout(o.root, rev)
	if err != nil {
		return nil, nil, err
	}
	defer done()
	report, err := runFitness(o, tree, rev, files)
	failed, ran = report.split()
	return failed, ran, err
}

// runFitness runs fitness on files in tree, a checkout of rev.
func runFitness(o options, tree, rev string, files []string) (fitnessReport, error) {
	var report fitnessReport
	args := append([]string{"--format=json"}, o.args...)
	for _, f := range files {
		args = append(args, "--file="+f)
	}
	r, err := runIn(o.ctx, tree, o.timeout, nil, o.fitness, args...)
	if err != nil || r.timedOut {
		return report, fmt.Errorf("fitness at %s: ran past %s or did not start: %v", rev, o.timeout, err)
	}
	if err := json.Unmarshal(r.stdout, &report); err != nil {
		return report, fmt.Errorf("fitness at %s printed no JSON report: %w\n%s", rev, err, lastLines(r.output, 5))
	}
	return report, nil
}

// split lists the checks that failed and every check that ran.
func (r fitnessReport) split() (failed, ran []string) {
	failed, ran = []string{}, []string{}
	for _, c := range r.Checks {
		if c.Status == "failed" {
			failed = append(failed, c.Name)
		}
		if c.Status != "skipped" {
			ran = append(ran, c.Name)
		}
	}
	return failed, ran
}

// without is list less the names in drop.
func without(list, drop []string) []string {
	out := []string{}
	for _, name := range list {
		if !slices.Contains(drop, name) {
			out = append(out, name)
		}
	}
	return out
}

// lastLines is the end of a command's output, to show why it failed.
func lastLines(output []byte, n int) string {
	lines := strings.Split(strings.TrimRight(string(output), "\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// reason is the first and last line of err, which say what failed and why.
func reason(err error) string {
	lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	if len(lines) == 1 {
		return lines[0]
	}
	return lines[0] + ": " + lines[len(lines)-1]
}
