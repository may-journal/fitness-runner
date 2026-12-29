package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/boxes"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/render"
)

// jsonFlag names the file that receives the run's performance report: each
// check's time, stage, files, binary size, and error lines, as JSON.
//
//fitness:usage --json=<file>
const jsonFlag = "--json"

// perfReport is the `--json` record of one run. The box diagram reads the
// same type, so the writer and the reader share one schema.
type perfReport = boxes.Report

// perfCheck is one check's entry in that record.
type perfCheck = boxes.Check

// jsonPath pulls `--json=<file>` out of argv, so neither check selection nor
// a single check's passthrough sees it.
func jsonPath(argv []string) (path string, rest []string, err error) {
	return oneValueFlag(argv, jsonFlag, "<file>")
}

// oneValueFlag pulls every `flag` and `flag=<value>` out of argv, accepting none
// or one valued flag; anything else is an error naming the form.
func oneValueFlag(argv []string, flag, form string) (value string, rest []string, err error) {
	flags, rest := splitFlag(argv, flag)
	if len(flags) == 0 {
		return "", rest, nil
	}
	value = strings.TrimPrefix(flags[0], flag+"=")
	if len(flags) > 1 || value == "" || value == flag {
		return "", nil, errors.New("use " + flag + "=" + form + " once")
	}
	return value, rest, nil
}

// splitFlag separates every `flag` and `flag=<value>` argument from the rest
// of argv.
func splitFlag(argv []string, flag string) (flags, rest []string) {
	for _, a := range argv {
		if a == flag || strings.HasPrefix(a, flag+"=") {
			flags = append(flags, a)
			continue
		}
		rest = append(rest, a)
	}
	return flags, rest
}

// wantsPerf reports whether a run's report has a reader: a `--json` file or
// the CI job summary.
func wantsPerf(path string) bool {
	return path != "" || isGitHubActions()
}

// perfFor builds the report every run proves itself by, and stats the
// binaries only when `--json` or the CI summary reads the sizes.
func perfFor(wanted bool, start time.Time, checks []resolved, outcomes []outcome, rows []render.Row, elapsedMs int64) perfReport {
	r := buildPerfReport(checks, outcomes, rows, elapsedMs)
	r.Start = start
	if wanted {
		withSizes(&r, checks)
	}
	return r
}

// buildPerfReport pairs each check with its row, in dispatch order.
func buildPerfReport(checks []resolved, outcomes []outcome, rows []render.Row, elapsedMs int64) perfReport {
	speed := budgetKeys()
	r := perfReport{ElapsedMs: elapsedMs, Checks: make([]perfCheck, len(checks))}
	for i, c := range checks {
		o := outcomes[i]
		r.Checks[i] = perfCheck{
			Name:         c.name,
			Ok:           rows[i].Ok,
			Ms:           rows[i].Ms,
			Stage:        stageOf(c),
			TimedOut:     o.timedOut,
			FilesChecked: rows[i].FilesChecked,
			ErrorLines:   len(rows[i].Errors),
			ProcessorMs:  o.cpu.Milliseconds(),
			NotStarted:   o.neverStarted || o.startErr != "",
			Reused:       o.reused,
			Cached:       o.cached,
		}
		r.Checks[i].Start, r.Checks[i].End = spanOf(o)
		withCalls(&r.Checks[i], o)
		withBudgets(&r.Checks[i], o.res, speed)
	}
	return r
}

// withCalls adds the tool calls o's result reported to c, their totals,
// and c's own processor time: its whole time less the calls'.
func withCalls(c *perfCheck, o outcome) {
	c.Calls = o.res.Calls
	for _, call := range c.Calls {
		c.CallMs += call.Ms
		c.CallProcessorMs += call.ProcessorMs
	}
	c.CallMs, c.CallProcessorMs = roundMs(c.CallMs), roundMs(c.CallProcessorMs)
	calls := time.Duration(c.CallProcessorMs * float64(time.Millisecond))
	c.OwnProcessorMs = max(0, o.cpu-calls).Milliseconds()
}

// roundMs rounds milliseconds to the microsecond, so a sum of calls reads
// without float noise.
func roundMs(ms float64) float64 {
	return math.Round(ms*1000) / 1000
}

// proven fails each row whose check did not prove it judged in this run,
// with its report entry. A kept result hides what changed since.
func proven(rows []render.Row, totals render.Totals, r *perfReport) ([]render.Row, render.Totals) {
	failed := false
	for i, c := range r.Checks {
		if why := c.Unproven(); why != "" {
			rows[i] = render.Row{Name: rows[i].Name, FilesChecked: -1, Ms: rows[i].Ms, Errors: []string{reuseFix(boxes.Doubt{Check: c.Name, Why: why})}}
			r.Checks[i].Ok, r.Checks[i].ErrorLines = false, 1
			failed = true
		}
	}
	if !failed {
		return rows, totals
	}
	tally := render.Totals{Ms: totals.Ms}
	for _, row := range rows {
		tally.Add(row)
	}
	return rows, tally
}

// recordFindings adds each failed check's findings to its report entry.
func recordFindings(r *perfReport, found [][]checkkit.Finding) {
	for i := range r.Checks {
		if !r.Checks[i].Ok {
			r.Checks[i].Findings = found[i]
		}
	}
}

// reuseFix is the failure line for a check whose result is unproven: what
// is wrong, why the rule exists, and the next step.
func reuseFix(d boxes.Doubt) string {
	return d.String() + ". Every run judges every file afresh, because a result kept from an earlier run hides what changed since. " +
		"Next: make " + d.Check + " start its own process and judge in this run, drop any reused or cached field from its result, then run fitness again."
}

// withSizes adds the runner's and each check's binary size to r.
func withSizes(r *perfReport, checks []resolved) {
	runner, _ := os.Executable()
	r.RunnerBytes = fileBytes(runner)
	for i, c := range checks {
		r.Checks[i].BinaryBytes = fileBytes(c.prog.Path)
	}
}

// spanOf is when o's process started and ended, or nil when it started
// none, since such a check has no span to draw.
func spanOf(o outcome) (start, end *time.Time) {
	if o.started.IsZero() {
		return nil, nil
	}
	return &o.started, &o.ended
}

// writePerfReport writes the report as indented JSON, creating its folder.
func writePerfReport(path string, r perfReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// fileBytes returns a file's size, or 0 when it cannot be read.
func fileBytes(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// runPerf prints each check's duration from a retained `--json` record,
// slowest first, with the stage whose total times it.
func runPerf(args []string) int {
	if len(args) != 1 {
		report.Error("fitness perf", errors.New("use fitness perf <report.json>"))
		return 2
	}
	r, err := readReport(args[0])
	if err != nil {
		report.Error("fitness perf", err)
		return 1
	}
	writeDurations(os.Stdout, r)
	doubts := r.Unproven()
	for _, d := range doubts {
		report.Error("fitness perf", errors.New(reuseFix(d)))
	}
	if len(doubts) > 0 {
		return 1
	}
	return 0
}

// writeDurations prints one row per check, slowest first, then the run's
// wall time.
func writeDurations(w io.Writer, r perfReport) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "CHECK\tSTAGE\tTIME\tRESULT")
	for _, c := range slowestFirst(r.Checks) {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", c.Name, orDash(c.Stage), took(c.Ms), c.Result())
	}
	_ = tw.Flush()
	fmt.Fprintf(w, "The run took %s.\n", took(r.ElapsedMs))
}
