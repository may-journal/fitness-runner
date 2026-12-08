// cspell:ignore worktree

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/boxes"
	"github.com/may-journal/fitness-runner/go/pkg/actions"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

func init() {
	register("build-main-fitness", "Build the fitness command of the PR's base branch into the runner's temp folder, for speed-reports to time against.", nil, buildMainFitness)
	register("speed-reports", "Run main's fitness and the PR's by turns, perfRuns times each, and save each run's --json report for the perf-vs-main check.", nil, speedReports)
	register("judge-speed", "Run the perf-vs-main check over the saved speed reports, once the installed checks hold it.", nil, judgeSpeed)
}

// speedCheck is the check that judges the saved reports. A check, not the
// runner, judges, so each repo tunes its margins like any other check.
const speedCheck = "perf-vs-main"

// mainFitness is where build-main-fitness puts the base branch's fitness.
func mainFitness() string {
	return filepath.Join(env("RUNNER_TEMP"), "main-fitness", "fitness")
}

// speedDir is where speed-reports saves the reports and the check reads them.
func speedDir() string {
	return filepath.Join(env("RUNNER_TEMP"), "fitness-speed")
}

// buildMainFitness checks out the PR's base branch beside this checkout and
// builds its fitness command.
func buildMainFitness(actions.Step, []string) error {
	tree := filepath.Join(env("RUNNER_TEMP"), "main-tree")
	return firstError(
		func() error {
			return actions.Run("git", "worktree", "add", "--detach", tree, "origin/"+env("GITHUB_BASE_REF"))
		},
		func() error {
			return actions.Run("go", "-C", filepath.Join(tree, "go"), "build", "-o", mainFitness(), "./cmd/fitness")
		},
	)
}

// speedRun is one side: its label in the report names, and the runner.
// Main's runner may predate the notStarted field, so its reports prove only
// that no result was kept, while the PR's prove every span.
type speedRun struct {
	label, runner string
	spans         bool
}

// speedReports is `fitness-ci speed-reports [<main fitness> <pr fitness>]`,
// run in the PR's checkout. Without arguments it times build-main-fitness's
// runner against go/bin/fitness, which build-fitness built.
func speedReports(_ actions.Step, args []string) error {
	main, pr, err := speedSides(args)
	if err != nil {
		return err
	}
	speed, err := conf.Speed(".")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(speedDir(), 0o755); err != nil {
		return err
	}
	if err := timeRounds(main, pr, speed.PerfRuns); err != nil {
		return actions.Fail("Speed reports: " + err.Error() + ".")
	}
	fmt.Printf("Saved %d reports from each side in %s for %s.\n", speed.PerfRuns, speedDir(), speedCheck)
	return nil
}

// timeRounds times each side runs times, by turns.
func timeRounds(main, pr speedRun, runs int) error {
	for i := range runs {
		for _, side := range turns(i, main, pr) {
			if err := side.time(i + 1); err != nil {
				return err
			}
		}
	}
	return nil
}

// speedSides is the two runners args name, or the CI's two by default.
func speedSides(args []string) (main, pr speedRun, err error) {
	if len(args) == 0 {
		args = []string{mainFitness(), "go/bin/fitness"}
	}
	if len(args) != 2 {
		return main, pr, errors.New("use fitness-ci speed-reports [<main fitness> <pr fitness>]")
	}
	return speedRun{label: "main", runner: args[0]}, speedRun{label: "pr", runner: args[1], spans: true}, nil
}

// turns is the order of round i: main first on even rounds, so a change in
// load hits both sides alike.
func turns(i int, main, pr speedRun) []speedRun {
	if i%2 == 0 {
		return []speedRun{main, pr}
	}
	return []speedRun{pr, main}
}

// time runs the side's runner over every file once and saves its report as
// <label>-<n>.json. It refuses a report that does not prove each check ran,
// and ignores the exit code, which the suite job judges.
func (s speedRun) time(n int) error {
	path := filepath.Join(speedDir(), fmt.Sprintf("%s-%d.json", s.label, n))
	_, _ = actions.Call{}.Combined(s.runner, "--all", "--json="+path)
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("the %s runner wrote no --json report on run %d. Only a report proves what ran. Next: run %s --all --json=run.json in this checkout and fix why it writes no report", s.label, n, s.runner)
	}
	r, err := boxes.Parse(data)
	if err != nil {
		return fmt.Errorf("the %s runner's report on run %d: %v. Next: make %s write a full --json report", s.label, n, err, s.runner)
	}
	if why := s.doubts(r); len(why) > 0 {
		return fmt.Errorf("the %s runner's report on run %d: %s. A timing of a result kept between runs measures nothing, so it is refused. Next: make every check start its process and judge in each run, then push again", s.label, n, joinDoubts(why))
	}
	return nil
}

// judgeSpeed runs the check over the saved reports. Until the pinned checks
// hold it, it says so and fails nothing, since the reports are saved.
func judgeSpeed(actions.Step, []string) error {
	if !exists(filepath.Join(env("FITNESS_CHECKS_DIR"), "fitness-check-"+speedCheck)) {
		actions.Notice("The pinned checks hold no " + speedCheck + " yet, so the saved reports wait in the fitness-speed artifact until a release brings it.")
		return nil
	}
	return actions.Run("go/bin/fitness", speedCheck, "--reports="+speedDir())
}

// joinDoubts reads each doubt as one clause.
func joinDoubts(doubts []boxes.Doubt) string {
	lines := make([]string, len(doubts))
	for i, d := range doubts {
		lines[i] = d.String()
	}
	return strings.Join(lines, "; ")
}

// doubts is why r proves no fresh run on this side. Any kept result counts,
// and on the PR's side so does a check without its own process span.
func (s speedRun) doubts(r boxes.Report) []boxes.Doubt {
	var out []boxes.Doubt
	for _, c := range r.Checks {
		if why := c.Unproven(); why != "" && s.judges(c) {
			out = append(out, boxes.Doubt{Check: c.Name, Why: why})
		}
	}
	return out
}

// judges reports whether a doubt about c counts on this side.
func (s speedRun) judges(c boxes.Check) bool {
	return s.spans || c.Reused || c.Cached
}
