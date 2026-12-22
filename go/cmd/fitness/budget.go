package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/boxes"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// budgeted is a `fitness` run from the command line, whose every check and
// test is held to its own budget. A hook keeps its own stage totals instead.
func budgeted(argv []string) int {
	result := runResult(argv)
	if result.err != nil {
		return result.code
	}
	// CI never fails on time, which there is the shared runner's, not the repo's.
	if mode := budgetKeys().BudgetMode; mode != conf.BudgetOff {
		return withinBudgets(result.perf, result.code, mode == conf.BudgetFail && !inCI())
	}
	return result.code
}

// withinBudgets names each check and test in perf past its budget. It fails
// the run for one when fails is set, and otherwise returns code.
func withinBudgets(perf perfReport, code int, fails bool) int {
	if names := timeless(perf); len(names) > 0 {
		fmt.Fprintf(os.Stderr, "fitness: no budget judged %s, whose output times no single test.\n", strings.Join(names, ", "))
	}
	slow := overBudget(perf)
	if len(slow) == 0 {
		return code
	}
	if fails {
		failSlow(slow)
		return 1
	}
	warnSlow(slow)
	return code
}

// warnSlow names every slow one on one line, so it buries no finding.
func warnSlow(slow []slowRun) {
	names := make([]string, len(slow))
	for i, s := range slow {
		names[i] = fmt.Sprintf("%s %d of %d ms", s.name, s.ms, s.budgetMs)
	}
	fmt.Fprintf(os.Stderr, "fitness: slow, but nothing fails for it (budgetMode in %s): %s\n", conf.FileName, strings.Join(names, ", "))
}

// failSlow reports each slow one as an error, then the rule.
func failSlow(slow []slowRun) {
	for _, s := range slow {
		report.Error("fitness budget", errors.New(s.String()))
	}
	fmt.Fprintln(os.Stderr, budgetRule())
}

// budgetRule says why a run past a budget is red, and the next step.
func budgetRule() string {
	speed := budgetKeys()
	return fmt.Sprintf("Each check and each test gets %d ms, plus %d%% for each use case after the first (firstUseCaseMs and useCaseScalePct in %s), so a slow one is named and nobody waits or skips the run. "+
		"Next: make each one named above faster, or split a test that proves several things; keep no result between runs, and never raise either key to pass.",
		speed.FirstUseCaseMs, speed.UseCaseScalePct, conf.FileName)
}

// slowRun is a check or test that ran past its budget.
type slowRun struct {
	name         string
	ms, budgetMs int64
	useCases     int
}

// String says how long it took, its use cases and its budget.
func (s slowRun) String() string {
	cases := "1 use case"
	if s.useCases != 1 {
		cases = fmt.Sprintf("%d use cases", s.useCases)
	}
	return fmt.Sprintf("%s took %d ms with %s, over its %d ms budget", s.name, s.ms, cases, s.budgetMs)
}

// overBudget lists each check and test in perf past its budget, slowest
// first.
func overBudget(perf perfReport) []slowRun {
	var slow []slowRun
	for _, c := range perf.Checks {
		if c.BudgetMs > 0 && c.Ms > c.BudgetMs {
			slow = append(slow, slowRun{c.Name, c.Ms, c.BudgetMs, c.UseCases})
		}
		slow = append(slow, slowTests(c)...)
	}
	slices.SortStableFunc(slow, func(a, b slowRun) int { return cmp.Compare(b.ms, a.ms) })
	return slow
}

// slowTests lists c's tests past their budgets.
func slowTests(c perfCheck) []slowRun {
	var slow []slowRun
	for _, t := range c.Tests {
		if ms := int64(t.Ms); ms > t.BudgetMs {
			slow = append(slow, slowRun{"test " + t.Name + " in " + c.Name, ms, t.BudgetMs, t.UseCases})
		}
	}
	return slow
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
