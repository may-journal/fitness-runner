package requirements

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// failMode is the config that turns a run past a budget red.
const failMode = `"budgetMode": "fail", `

func Test0012_1(t *testing.T) {
	cases{
		{"a check that takes 1.5 s with one use case, then with 101, 11 at a scale of 1, 1 at 20000 ms and 3 at 200 ms and a scale of 50", func(t *testing.T) {
			t.Parallel()
			out, code, c := budgetOf(t, 0, failMode)
			sees(t, out, code, 1, "fitness budget: pause took", "with 1 use case, over its 1000 ms budget", "gets 1000 ms, plus 10% for each use case after the first (firstUseCaseMs and useCaseScalePct in .fitnessrc.json)",
				"so a slow one is named and nobody waits or skips the run", "Next: make each one named above faster", "never raise either key to pass")
			hasBudget(t, c, 1, 1000)
			out, code, c = budgetOf(t, 101, failMode)
			sees(t, out, code, 0)
			hasBudget(t, c, 101, 11000)
			out, code, c = budgetOf(t, 11, failMode+`"useCaseScalePct": 1, `)
			sees(t, out, code, 1, "with 11 use cases, over its 1100 ms budget", "plus 1% for each use case after the first")
			hasBudget(t, c, 11, 1100)
			out, code, c = budgetOf(t, 1, failMode+`"firstUseCaseMs": 20000, `)
			sees(t, out, code, 0)
			hasBudget(t, c, 1, 20000)
			out, code, c = budgetOf(t, 3, failMode+`"firstUseCaseMs": 200, "useCaseScalePct": 50, `)
			sees(t, out, code, 1, "with 3 use cases, over its 400 ms budget", "gets 200 ms, plus 50%")
			hasBudget(t, c, 3, 400)
		}},
		{"two slow checks beside a quick one, with `budgetMode` unset, at `warn` and at `off`", func(t *testing.T) {
			t.Parallel()
			for _, mode := range []string{"", `"budgetMode": "warn", `, `"budgetMode": "off", `} {
				repo := tight(t, pacedChecks(mode))
				record := filepath.Join(t.TempDir(), "fitness.json")
				out, code := fitness(t, repo, nil, "--policy=external", "--checks=pause,slower,quick", "--json="+record)
				sees(t, out, code, 0)
				warning := regexp.MustCompile(`(?m)^fitness: slow, but nothing fails for it \(budgetMode in \.fitnessrc\.json\): slower \d+ of 1000 ms, pause \d+ of 1000 ms$`)
				if quiet := strings.Contains(mode, "off"); warning.MatchString(out) == quiet || quiet && strings.Contains(strings.ToLower(out), "budget") {
					t.Errorf("with %q the run must print one warning line, or nothing about budgets when off:\n%s", mode, out)
				}
				raw, err := os.ReadFile(record)
				mustDo(t, err)
				var report perfReport
				mustDo(t, json.Unmarshal(raw, &report))
				hasBudget(t, reported(t, report, "slower"), 1, 1000)
			}
		}},
		{"a `budgetMode` fitness does not know", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, tight(t, pacedChecks(`"budgetMode": "loud", `)), nil, "--policy=external", "--checks=quick")
			sees(t, out, code, 1, `.fitnessrc.json sets budgetMode to "loud"; use warn, fail or off`)
		}},
		{"checks with two and eleven use cases, with both keys unset and at zero", func(t *testing.T) {
			t.Parallel()
			for _, scale := range []string{"", `"firstUseCaseMs": 0, "useCaseScalePct": 0, `} {
				_, _, c := budgetOf(t, 2, scale)
				hasBudget(t, c, 2, 1100)
				_, _, c = budgetOf(t, 11, scale)
				hasBudget(t, c, 11, 2000)
			}
		}},
		{"a branch whose PR closes a Plan and an ordinary issue", func(t *testing.T) {
			t.Parallel()
			repo := branchRepo(t, nil)
			pr := branchAnswer(t, repo, "test(app): add one file", prPR(11)+"\nCloses #12\n")
			rp := standIn(t, map[string][]response{"gh": branchGitHub(pr, issuePR(t, 11, planBody("- [x] Write the tests."), "Plan"), issuePR(t, 12, "An ordinary issue.", "bug"))})
			_, report := selectedReport(t, repo, rp.env, "--checks=local-branch")
			// The suite gives this example a first use case of 120000 ms.
			hasBudget(t, reported(t, report, "local-branch"), 2, 132000)
		}},
	}.run(t)
}

// budgetOf runs a check that takes 1.5 s and reports
// useCases, or none at 0, under config's extra keys. It returns what the run
// printed, its exit code and the check's report entry.
func budgetOf(t *testing.T, useCases int, config string) (string, int, perfCheck) {
	t.Helper()
	verdict := passing
	if useCases > 0 {
		verdict = fmt.Sprintf(`{"ok": true, "errors": [], "filesChecked": 1, "useCases": %d}`, useCases)
	}
	repo := tight(t, map[string]string{
		".fitnessrc.json":            "{" + config + `"localChecks": "checks"}` + "\n",
		"checks/fitness-check-pause": pauseCheck("1.5", verdict),
	})
	return budgetRun(t, repo, nil, "pause")
}

// pacedChecks is a repo of three checks under config's extra keys: pause
// takes 1.5 s, slower 2.5 s and quick no time.
func pacedChecks(config string) map[string]string {
	named := func(name, seconds string) string {
		return strings.Replace(pauseCheck(seconds, passing), `"pause"`, `"`+name+`"`, 1)
	}
	return map[string]string{
		".fitnessrc.json":             "{" + config + `"localChecks": "checks"}` + "\n",
		"checks/fitness-check-pause":  pauseCheck("1.5", passing),
		"checks/fitness-check-slower": named("slower", "2.5"),
		"checks/fitness-check-quick":  named("quick", "0"),
	}
}

// tight is happyRepo with files, under their config or the defaults, without
// the roomy budget the suite gives an example.
func tight(t *testing.T, files map[string]string) string {
	t.Helper()
	repo := example(t, "happyRepo", files)
	commit(t, repo, map[string]string{".fitnessrc.json": cmp.Or(files[".fitnessrc.json"], "{}\n")}, "chore(config): keep the budget the Given sets")
	return repo
}

// budgetRun runs the check named check alone in repo under env. It returns
// what the run printed, its exit code and the check's report entry.
func budgetRun(t *testing.T, repo string, env []string, check string) (string, int, perfCheck) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "fitness.json")
	out, code := fitness(t, repo, env, "--policy=external", "--checks="+check, "--json="+record)
	raw, err := os.ReadFile(record)
	mustDo(t, err)
	var report perfReport
	mustDo(t, json.Unmarshal(raw, &report))
	return out, code, reported(t, report, check)
}

// hasBudget fails unless the report gives c useCases and budgetMs.
func hasBudget(t *testing.T, c perfCheck, useCases int, budgetMs int64) {
	t.Helper()
	if c.UseCases != useCases || c.BudgetMs != budgetMs {
		t.Errorf("want the report to give %s %d use cases and a %d ms budget, got %+v", c.Name, useCases, budgetMs, c)
	}
}

func Test0012_2(t *testing.T) {
	cases{
		{"a check whose result says it was reused, and one whose result says it was cached", func(t *testing.T) {
			t.Parallel()
			for _, mark := range []string{"reused", "cached"} {
				kept := `{"ok": true, "errors": [], "filesChecked": 1, "` + mark + `": true}`
				repo := example(t, "happyRepo", localCheck("kept", kept))
				record := filepath.Join(t.TempDir(), "fitness.json")
				out, code := fitness(t, repo, nil, "--policy=external", "--checks=kept", "--json="+record)
				sees(t, out, code, 1, "kept is marked reused or cached, so it judged nothing in this run",
					"because a result kept from an earlier run hides what changed since", "Next: make kept start its own process and judge in this run")
				var report perfReport
				raw, err := os.ReadFile(record)
				mustDo(t, err)
				mustDo(t, json.Unmarshal(raw, &report))
				if c := reported(t, report, "kept"); c.Ok || !(c.Reused || c.Cached) {
					t.Errorf("the report must mark kept %s and failed, got %+v", mark, c)
				}
			}
		}},
		{"a run of every check", func(t *testing.T) {
			t.Parallel()
			_, report := withReport(t, example(t, "happyRepo", nil))
			for _, c := range report.Checks {
				if !ranAfresh(c) {
					t.Errorf("every check must show its own process start and end and no reuse, got %+v", c)
				}
			}
		}},
	}.run(t)
}

// ranAfresh reports whether c shows a process span of its own and no reuse.
func ranAfresh(c perfCheck) bool {
	return !c.Start.IsZero() && !c.End.Before(c.Start) && !c.Reused && !c.Cached
}

func Test0012_3(t *testing.T) {
	cases{
		{"a `--json` report whose check has no process start and end, and one whose check is marked cached", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			dir := t.TempDir()
			entries := map[string]string{
				"no-span.json": `{"name": "cspell", "ok": true, "ms": 4, "stage": "fast", "filesChecked": 1}`,
				"cached.json":  `{"name": "cspell", "ok": true, "ms": 4, "stage": "fast", "filesChecked": 1, "start": "2026-12-07T10:00:00Z", "end": "2026-12-07T10:00:01Z", "cached": true}`,
			}
			wants := map[string]string{"no-span.json": "cspell has no process start and end", "cached.json": "cspell is marked reused or cached"}
			for name, entry := range entries {
				path := filepath.Join(dir, name)
				mustDo(t, os.WriteFile(path, []byte(`{"start": "2026-12-07T10:00:00Z", "elapsedMs": 5, "checks": [`+entry+`]}`), 0o644))
				out, code := fitness(t, repo, nil, "perf", path)
				sees(t, out, code, 1, wants[name], "Every run judges every file afresh", "Next: make cspell start its own process")
			}
		}},
	}.run(t)
}

// pauseCheck is a local check named pause that waits seconds, then prints
// verdict.
func pauseCheck(seconds, verdict string) string {
	return "#!/bin/sh\n[ \"$1\" = --describe ] && { echo '{\"name\": \"pause\"}'; exit 0; }\nsleep " + seconds + "\necho '" + verdict + "'\n"
}

func Test0012_4(t *testing.T) {
	cases{
		{"this repo's CI building its base branch's fitness beside the checkout", func(t *testing.T) {
			t.Parallel()
			repo, temp := t.TempDir(), t.TempDir()
			commit(t, repo, map[string]string{"go/go.mod": "module main\n"}, "build(go): add the module")
			git(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
			run := runFitnessCI(t, ciStep{file: "ci.yml", command: "build-main-fitness", dir: repo, env: []string{"RUNNER_TEMP=" + temp, "GITHUB_BASE_REF=main"},
				saved: map[string][]response{"go": {{Match: []string{"build"}}}}})
			sees(t, run.out, run.code, 0)
			tree := filepath.Join(temp, "main-tree")
			if _, err := os.Stat(filepath.Join(tree, "go", "go.mod")); err != nil {
				t.Errorf("want main checked out beside the checkout at %s: %v", tree, err)
			}
			if got := run.rp.calls("go"); !slices.Equal(got, []string{"-C " + filepath.Join(tree, "go") + " build -o " + filepath.Join(temp, "main-fitness", "fitness") + " ./cmd/fitness"}) {
				t.Errorf("want main's fitness built into the temp folder, got go calls %q", got)
			}
		}},
		{"main's runner and this PR's, timed with `perfRuns` unset and then set to 3", func(t *testing.T) {
			t.Parallel()
			timedByTurns(t, "", 5)
			timedByTurns(t, `{"perfRuns": 3}`, 3)
		}},
		{"a PR runner whose report has a check with no process start and end, or marked cached", func(t *testing.T) {
			t.Parallel()
			for _, marks := range []string{``, `"start": "2026-12-07T10:00:00Z", "end": "2026-12-07T10:00:01Z", "cached": true, `} {
				run, _ := speedReports(t, speedRunner("main", proven), speedRunner("pr", marks), "")
				sees(t, run.out, run.code, 1, "Speed reports: the pr runner's report on run 1: cspell", "A timing of a result kept between runs measures nothing",
					"Next: make every check start its process and judge in each run")
			}
		}},
		{"a main runner older than notStarted, whose report has a check with no process start and end", func(t *testing.T) {
			t.Parallel()
			run, _ := speedReports(t, speedRunner("main", ``), speedRunner("pr", proven), "")
			sees(t, run.out, run.code, 0, "Saved 5 reports from each side")
			run, _ = speedReports(t, speedRunner("main", `"cached": true, `), speedRunner("pr", proven), "")
			sees(t, run.out, run.code, 1, "Speed reports: the main runner's report on run 1: cspell is marked reused or cached")
		}},
		{"saved reports, with checks pinned before perf-vs-main and then with it", func(t *testing.T) {
			t.Parallel()
			run, _ := judgeSpeed(t, false, 0)
			sees(t, run.out, run.code, 0, "::notice::The pinned checks hold no perf-vs-main yet, so the saved reports wait in the fitness-speed artifact")
			for _, exit := range []int{0, 1} {
				run, calls := judgeSpeed(t, true, exit)
				sees(t, run.out, run.code, exit)
				if got := calls; got != "perf-vs-main --reports="+filepath.Join(run.temp, "fitness-speed")+"\n" {
					t.Errorf("want perf-vs-main run over the saved reports, got calls %q", got)
				}
			}
		}},
	}.run(t)
}

// proven is the span a stand-in report gives each check.
const proven = `"start": "2026-12-07T10:00:00Z", "end": "2026-12-07T10:00:01Z", `

// speedRunner is a stand-in fitness for side. It notes each run in $ORDER
// and writes a `--json` report of cspell, its entry led by marks.
func speedRunner(side, marks string) string {
	return `#!/bin/sh
for a; do case "$a" in --json=*) out="${a#--json=}" ;; esac; done
echo ` + side + ` >>"$ORDER"
printf '{"start": "2026-12-07T10:00:00Z", "elapsedMs": 10, "checks": [{"name": "cspell", "ok": true, "ms": 5, "stage": "fast", "filesChecked": 1, ` + marks + `"cpuMs": 4}]}\n' >"$out"
`
}

// speedReports runs the speed-reports step with main and pr as runners and
// returns the order the sides ran in. The checkout's config is set when given.
func speedReports(t *testing.T, main, pr, config string) (ciRun, string) {
	t.Helper()
	dir, temp := t.TempDir(), t.TempDir()
	files := map[string]string{"go/bin/fitness": pr}
	if config != "" {
		files[".fitnessrc.json"] = config + "\n"
	}
	write(t, dir, files)
	write(t, filepath.Join(temp, "main-fitness"), map[string]string{"fitness": main})
	order := filepath.Join(t.TempDir(), "order")
	run := runFitnessCI(t, ciStep{file: "ci.yml", command: "speed-reports", dir: dir, env: []string{"RUNNER_TEMP=" + temp, "ORDER=" + order}})
	run.temp = temp
	got, _ := os.ReadFile(order)
	return run, string(got)
}

// judgeSpeed runs the judge-speed step, with the pinned checks holding
// perf-vs-main when pinned, and returns the arguments the PR's fitness got.
// That fitness exits with exit.
func judgeSpeed(t *testing.T, pinned bool, exit int) (ciRun, string) {
	t.Helper()
	dir, temp, checks := t.TempDir(), t.TempDir(), t.TempDir()
	if pinned {
		write(t, checks, map[string]string{"fitness-check-perf-vs-main": "#!/bin/sh\n"})
	}
	calls := filepath.Join(t.TempDir(), "calls")
	write(t, dir, map[string]string{"go/bin/fitness": fmt.Sprintf("#!/bin/sh\necho \"$*\" >>%q\nexit %d\n", calls, exit)})
	run := runFitnessCI(t, ciStep{file: "ci.yml", command: "judge-speed", dir: dir, env: []string{"RUNNER_TEMP=" + temp, "FITNESS_CHECKS_DIR=" + checks}})
	logged, _ := os.ReadFile(calls)
	run.temp = temp
	return run, string(logged)
}

func Test0012_5(t *testing.T) {
	cases{
		{"a 1.5 s check with one use case and `budgetMode` at `fail`, in a CI job of either kind", func(t *testing.T) {
			t.Parallel()
			slow := with(localCheck("pause", passing), map[string]string{".fitnessrc.json": "{" + failMode + `"localChecks": "checks"}`, "checks/fitness-check-pause": pauseCheck("1.5", passing)})
			for _, env := range []string{"CI=true", "GITHUB_ACTIONS=true"} {
				out, code, c := budgetRun(t, tight(t, slow), []string{env}, "pause")
				sees(t, out, code, 0, "fitness: slow, but nothing fails for it", "of 1000 ms")
				hasBudget(t, c, 1, 1000)
				if c.Ms < 1500 {
					t.Errorf("with %s the report must record the check's time, got %d ms", env, c.Ms)
				}
			}
		}},
	}.run(t)
}

// timedByTurns runs speed-reports under config and asserts runs reports a
// side, saved for perf-vs-main, with the sides timed by turns.
func timedByTurns(t *testing.T, config string, runs int) {
	t.Helper()
	run, order := speedReports(t, speedRunner("main", proven), speedRunner("pr", proven), config)
	sees(t, run.out, run.code, 0, fmt.Sprintf("Saved %d reports from each side", runs), "for perf-vs-main")
	if want := strings.Repeat("main\npr\npr\nmain\n", 3)[:len("main\npr\n")*runs]; order != want {
		t.Errorf("want the sides timed by turns, main first on odd runs, got order %q", order)
	}
	for i := 1; i <= runs; i++ {
		for _, side := range []string{"main", "pr"} {
			if _, err := os.Stat(filepath.Join(run.temp, "fitness-speed", fmt.Sprintf("%s-%d.json", side, i))); err != nil {
				t.Errorf("want %s's report of run %d saved for perf-vs-main: %v", side, i, err)
			}
		}
	}
}

// swiftLog, xcodeLog, goLog and vitestLog are lines real test runs printed,
// their names shortened. Each holds one test past its budget and one inside.
const (
	swiftLog = `✔ Test test0004_3(_:) with 9 test cases passed after 2.205 seconds.
✔ Test test0002_4(_:) with 3 test cases passed after 1.002 seconds.
✔ Suite GridTests passed after 2.411 seconds.
✔ Test run with 59 tests in 15 suites passed after 44.182 seconds.`
	xcodeLog = `Test Case '-[AppSystemRequirements.JoinTests test0005_1]' passed (11.348 seconds).
Test Case '-[AppRequirements.JoinTests test0005_2]' passed (0.161 seconds).`
	goLog = `=== RUN   Test0069_4
--- PASS: Test0069_4 (4.60s)
    --- PASS: Test0069_4/a_check (1.10s)
        --- PASS: Test0069_4/a_check/twice (1.10s)
    --- PASS: Test0069_4/a_test (3.50s)
--- PASS: Test0069_1 (0.22s)`
	vitestLog = ` ✓ tests/ab.test.ts > 0009 A/B Tests > 0009.1 the service lists the test 1203ms
 ✓ tests/ab.test.ts > 0009 A/B Tests > 0009.2 the service lists none 1ms`
)

func Test0012_6(t *testing.T) {
	cases{
		{"a Go check that runs a test tool through checkkit.Exec, as Swift Testing, XCTest, go test and Vitest print it", func(t *testing.T) {
			t.Parallel()
			for log, want := range map[string][]string{
				swiftLog:  {"test test0004_3(_:) in suite took 2205 ms with 9 use cases, over its 1800 ms budget"},
				xcodeLog:  {"test -[AppSystemRequirements.JoinTests test0005_1] in suite took 11348 ms with 1 use case, over its 1000 ms budget"},
				goLog:     {"test Test0069_4 in suite took 4600 ms with 2 use cases, over its 1100 ms budget"},
				vitestLog: {"0009.1 the service lists the test in suite took 1203 ms with 1 use case, over its 1000 ms budget"},
			} {
				out, code, c := budgetRun(t, tight(t, with(toolCheck(t, "suite", log), map[string]string{".fitnessrc.json": `{"budgetMode": "fail"}`})), nil, "suite")
				sees(t, out, code, 1, append(want, "Next: make each one named above faster")...)
				if n := strings.Count(out, "fitness budget:"); n != 1 || len(c.Tests) != 2 {
					t.Errorf("want 2 tests reported and 1 past its budget, got %d past and %+v:\n%s", n, c.Tests, out)
				}
			}
		}},
		{"a test runner that takes 1.5 s, whose tests keep their budgets, and one that times no test", func(t *testing.T) {
			t.Parallel()
			kept := `{"ok": true, "errors": [], "filesChecked": 1, "tests": [{"name": "adds", "ms": 900, "useCases": 1}, {"name": "sorts", "ms": 1900, "useCases": 11}]}`
			out, code, c := budgetRun(t, tight(t, suiteCheck(kept)), nil, "suite")
			sees(t, out, code, 0)
			if len(c.Tests) != 2 || c.Tests[0].BudgetMs != 1000 || c.Tests[1].BudgetMs != 2000 || c.Tests[1].UseCases != 11 {
				t.Errorf("want each test's use cases and budget in the report, got %+v", c.Tests)
			}
			out, code, _ = budgetRun(t, tight(t, suiteCheck(passing)), nil, "suite")
			sees(t, out, code, 0, "fitness: no budget judged suite, whose output times no single test")
			// Without -v, go test prints only the case that failed.
			quiet := "--- FAIL: Test0069_4 (4.60s)\n    --- FAIL: Test0069_4/a_check (1.10s)\nFAIL"
			out, code, _ = budgetRun(t, tight(t, with(toolCheck(t, "suite", quiet), map[string]string{".fitnessrc.json": `{"budgetMode": "fail"}`})), nil, "suite")
			sees(t, out, code, 0, "fitness: no budget judged suite")
		}},
		{"a bundle whose test runner runs a test tool in the process its checks share", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			pids := filepath.Join(t.TempDir(), "pids")
			env := envBundles(serveBundles(t, dir, false), t.TempDir(), pids, "BUNDLE_TEST_LOG="+swiftLog)
			repo := repoBundlesNamed(t)
			config := "{" + failMode + `"firstUseCaseMs": 1000, "checkVersions": {"todo-free": "v1"}, "bundles": [{"repo": "` + repoBundles + `", "version": "` + versionBundles + `"}]}`
			write(t, repo, map[string]string{".fitnessrc.json": config})
			out, code := runBundles(t, repo, env, checksBundles)
			sees(t, out, code, 1, "test test0004_3(_:) in go-count took 2205 ms with 9 use cases, over its 1800 ms budget")
			oneProcessBundles(t, pids, out)
		}},
	}.run(t)
}

// suiteCheck is a repo whose test runner takes 1.5 s, then prints verdict.
func suiteCheck(verdict string) map[string]string {
	return map[string]string{
		".fitnessrc.json":            "{" + failMode + `"localChecks": "checks"}` + "\n",
		"checks/fitness-check-suite": "#!/bin/sh\n[ \"$1\" = --describe ] && { echo '{\"name\": \"suite\", \"stage\": \"tests\"}'; exit 0; }\nsleep 1.5\necho '" + verdict + "'\n",
	}
}

func Test0012_7(t *testing.T) {
	cases{
		{"a Go check that runs a busy shell loop three times through checkkit.Exec", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", toolCallsCheck(t))
			_, report := selectedReport(t, repo, nil, "--checks=tool-calls")
			c := reported(t, report, "tool-calls")
			if len(c.Calls) != toolCalls {
				t.Fatalf("want the report to count %d tool calls, got %+v", toolCalls, c)
			}
			timesEachCall(t, c)
			if c.OwnProcessorMs >= int64(c.CallProcessorMs) || c.OwnProcessorMs > c.ProcessorMs-int64(c.CallProcessorMs)+1 {
				t.Errorf("want the check's own CPU to leave out its calls' %v ms, got own %d ms of %d ms", c.CallProcessorMs, c.OwnProcessorMs, c.ProcessorMs)
			}
		}},
	}.run(t)
}

// timesEachCall fails unless each of c's calls names sh -c with a wall and
// CPU time, and c totals them.
func timesEachCall(t *testing.T, c perfCheck) {
	t.Helper()
	var cpu float64
	for _, call := range c.Calls {
		if !shellTimed(call) {
			t.Errorf("want each call named sh -c, without its script, and timed in wall and CPU time, got %+v", call)
		}
		cpu += call.ProcessorMs
	}
	if c.CallMs <= 0 || math.Abs(c.CallProcessorMs-cpu) > 0.01 {
		t.Errorf("want the calls' wall and CPU time totalled, got callMs %v and callCpuMs %v for calls summing %v", c.CallMs, c.CallProcessorMs, cpu)
	}
}

// shellTimed reports whether call names sh -c alone, leaving out the
// script, and has a wall and CPU time.
func shellTimed(call toolCall) bool {
	return call.Command == "sh -c" && call.Ms > 0 && call.ProcessorMs > 0
}

// toolCalls is how many busy tool calls toolCallsCheck makes.
const toolCalls = 3

// toolCallsCheck is a repo whose Go check runs toolCalls busy shell loops
// through checkkit.Exec and passes.
func toolCallsCheck(t *testing.T) map[string]string {
	t.Helper()
	return builtCheck(t, "tool-calls", "",
		fmt.Sprintf("\tfor range %d {\n", toolCalls)+
			"\t\tif o := checkkit.Exec(exec.Command(\"sh\", \"-c\", \"i=0; while [ $i -lt 100000 ]; do i=$((i+1)); done\")); o.Err != nil {\n"+
			"\t\t\treturn check.Result{}, o.Err\n\t\t}\n\t}\n"+
			"\treturn check.Pass(0), nil\n", toolImports...)
}

// toolCheck is a repo whose Go test runner, name, runs a tool that prints
// log through checkkit.Exec, and passes.
func toolCheck(t *testing.T, name, log string) map[string]string {
	t.Helper()
	return builtCheck(t, name, "Tests: true, ",
		fmt.Sprintf("\to := checkkit.Exec(exec.Command(\"printf\", \"%%s\", %q))\n", log)+
			"\treturn check.Pass(1), o.Err\n", toolImports...)
}

// toolImports are the packages a check that runs a tool imports.
var toolImports = []string{"os/exec", "github.com/may-journal/fitness-runner/go/pkg/checkkit"}

// builtCheck is a repo whose Go check runs body, with fields added to its
// check.Check and imports beside the SDK. A fresh folder in its source makes it build on this SDK.
func builtCheck(t *testing.T, name, fields, body string, imports ...string) map[string]string {
	t.Helper()
	sdk, err := filepath.Abs("..")
	mustDo(t, err)
	return map[string]string{
		"fitness/go.mod": "module example.com/repo/fitness\n\ngo 1.26\n\nrequire github.com/may-journal/fitness-runner/go v0.0.0\n\n" +
			"replace github.com/may-journal/fitness-runner/go => " + sdk + "\n",
		"fitness/" + name + "/README.md": "# A Tool Check\n\nRuns tools, and passes.\n",
		"fitness/" + name + "/main.go": "// Package main runs tools, built from " + t.TempDir() + ".\npackage main\n\n" +
			"import (\n\t\"" + strings.Join(append(imports, "github.com/may-journal/fitness-runner/go/check"), "\"\n\t\"") + "\"\n)\n\n" +
			"var rule = check.Check{" + fields + "Run: func(ctx *check.Context) (check.Result, error) {\n" + body + "}}\n\n" +
			"func main() { check.Main(rule) }\n",
	}
}
