package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/boxes"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// budgeted is a `fitness` run from the command line, whose every check and
// test is held to its own budget. A hook runs the suite through run, under
// its own stage totals instead.
func budgeted(argv []string) int {
	result := runResult(argv)
	if result.err != nil {
		return result.code
	}
	return withinBudgets(result.perf, result.code)
}

// withinBudgets fails a local run when a check or test in perf ran past its
// budget, naming each. In CI it only prints them.
func withinBudgets(perf perfReport, code int) int {
	if names := timeless(perf); len(names) > 0 {
		fmt.Fprintf(os.Stderr, "fitness: no budget judged %s, whose output times no single test.\n", strings.Join(names, ", "))
	}
	slow := overBudget(perf)
	switch {
	case len(slow) == 0:
		return code
	case inCI():
		fmt.Fprintf(os.Stderr, "fitness: %s\nfitness: CI records these times and fails nothing, since a shared runner's time is the machine's, not the repo's.\n",
			strings.Join(slow, "\nfitness: "))
		return code
	}
	for _, line := range slow {
		report.Error("fitness budget", errors.New(line))
	}
	fmt.Fprintln(os.Stderr, budgetRule())
	return 1
}

// budgetRule says why a run past a budget is red, and the next step.
func budgetRule() string {
	speed := budgetKeys()
	return fmt.Sprintf("Each check and each test gets %d ms, plus %d%% for each use case after the first (firstUseCaseMs and useCaseScalePct in %s), so a slow one is named and nobody waits or skips the run. "+
		"Next: make each one named above faster, or split a test that proves several things; keep no result between runs, and never raise either key to pass.",
		speed.FirstUseCaseMs, speed.UseCaseScalePct, conf.FileName)
}

// overBudget says, for each check and test in perf past its budget, how long
// it took, its use cases and its budget.
func overBudget(perf perfReport) []string {
	var slow []string
	for _, c := range perf.Checks {
		if c.BudgetMs > 0 && c.Ms > c.BudgetMs {
			slow = append(slow, pastBudget(c.Name, c.Ms, c.UseCases, c.BudgetMs))
		}
		slow = append(slow, slowTests(c)...)
	}
	return slow
}

// slowTests is a line for each of c's tests past its budget.
func slowTests(c perfCheck) []string {
	var slow []string
	for _, t := range c.Tests {
		if ms := int64(t.Ms); ms > t.BudgetMs {
			slow = append(slow, pastBudget("test "+t.Name+" in "+c.Name, ms, t.UseCases, t.BudgetMs))
		}
	}
	return slow
}

// pastBudget is the line naming one check or test past its budget.
func pastBudget(name string, ms int64, useCases int, budgetMs int64) string {
	cases := "1 use case"
	if useCases != 1 {
		cases = fmt.Sprintf("%d use cases", useCases)
	}
	return fmt.Sprintf("%s took %d ms with %s, over its %d ms budget", name, ms, cases, budgetMs)
}

// timeless names the checks of the tests stage that ran but gave no test's
// time, so a run says what no budget judged.
func timeless(perf perfReport) []string {
	var names []string
	for _, c := range perf.Checks {
		if c.Stage == checkkit.StageTests && c.FilesChecked > 0 && len(c.Tests) == 0 {
			names = append(names, c.Name)
		}
	}
	return names
}

// withBudgets gives c the use cases and budgets its result r earns under
// speed's keys. A test runner takes minutes by design, so its tests have
// budgets and it has none.
func withBudgets(c *perfCheck, r checkkit.Result, speed conf.Config) {
	if c.Stage != checkkit.StageTests {
		c.UseCases = max(r.UseCases, 1)
		c.BudgetMs = budgetMs(c.UseCases, speed)
		return
	}
	for _, t := range r.Tests {
		t.UseCases = max(t.UseCases, 1)
		c.Tests = append(c.Tests, boxes.Test{TestRun: t, BudgetMs: budgetMs(t.UseCases, speed)})
	}
}

// budgetMs is the budget of useCases use cases in milliseconds: speed's
// firstUseCaseMs, plus its useCaseScalePct percent for each after the first.
func budgetMs(useCases int, speed conf.Config) int64 {
	first := int64(speed.FirstUseCaseMs)
	return first + int64(useCases-1)*int64(speed.UseCaseScalePct)*first/100
}

// budgetKeys is the repo's speed keys.
func budgetKeys() conf.Config {
	root, _ := os.Getwd()
	speed, _ := conf.Speed(root) // setup already failed on a bad config
	return speed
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
