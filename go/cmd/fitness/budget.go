package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// fetchSpent counts the nanoseconds this run spent downloading checks,
// which the run budget leaves out, since a download is no judging.
var fetchSpent atomic.Int64

// timedFetch runs fetch and adds its time to fetchSpent.
func timedFetch[T any](fetch func() (T, error)) (T, error) {
	start := time.Now()
	defer func() { fetchSpent.Add(int64(time.Since(start))) }()
	return fetch()
}

// budgeted is a `fitness` run from the command line, held to runBudgetMs.
// A hook runs the suite through run, under its own stage totals instead.
func budgeted(argv []string) int {
	start := time.Now()
	result := runResult(argv)
	if result.err != nil {
		return result.code
	}
	perfPath, _, _ := jsonPath(argv) // runResult already refused a bad flag
	return withinBudget(start, result.code, perfPath)
}

// withinBudget fails a local run over the repo's runBudgetMs, counting wall
// time since start less downloads and test runners past the fast checks. It
// records that time in the `--json` report, and in CI it only prints it.
func withinBudget(start time.Time, code int, perfPath string) int {
	root, _ := os.Getwd()
	speed, _ := conf.Speed(root) // setup already failed on a bad config
	took := (time.Since(start) - time.Duration(fetchSpent.Load()+testsPast.Load())).Milliseconds()
	if past := testsPast.Load(); past > 0 {
		fmt.Fprintf(os.Stderr, "fitness: the test runners took %d ms, %d ms past the fast checks, which runBudgetMs in %s leaves out.\n",
			time.Duration(testsTook.Load()).Milliseconds(), time.Duration(past).Milliseconds(), conf.FileName)
	}
	if err := recordRunMs(perfPath, took); err != nil {
		report.Error("fitness --json", err)
		return 1
	}
	if inCI() {
		fmt.Fprintf(os.Stderr, "fitness: the run took %d ms against its %d ms budget (runBudgetMs in %s); "+
			"CI records it and fails nothing, since a shared runner's time is the machine's, not the repo's.\n",
			took, speed.RunBudgetMs, conf.FileName)
		return code
	}
	if took <= int64(speed.RunBudgetMs) {
		return code
	}
	report.Error("fitness run budget", fmt.Errorf("%s", overBudget(took, int64(speed.RunBudgetMs))))
	return 1
}

// overBudget is the failure line for a run past its budget. It says what
// is wrong, why the rule exists, and the next step.
func overBudget(tookMs, budgetMs int64) string {
	return fmt.Sprintf("the run took %d ms, over its %d ms budget (runBudgetMs in %s). "+
		"A full run stays under 1 s, or 2 s in a monorepo, so every change gets judged at once and nobody waits or skips the run. "+
		"Next: run fitness --json=run.json, then fitness perf run.json, and make the slowest check faster; keep no result between runs, and never raise runBudgetMs to pass.",
		tookMs, budgetMs, conf.FileName)
}

// inCI reports whether the run is a CI job's, which sets CI or
// GITHUB_ACTIONS; a developer's terminal and hooks set neither.
func inCI() bool {
	for _, name := range []string{"CI", "GITHUB_ACTIONS"} {
		if v := os.Getenv(name); v != "" && v != "false" && v != "0" {
			return true
		}
	}
	return false
}

// recordRunMs adds the time the run budget judged to the `--json` report at
// path, when the run wrote one.
func recordRunMs(path string, tookMs int64) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var r perfReport
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	r.RunMs = tookMs
	return writePerfReport(path, r)
}
