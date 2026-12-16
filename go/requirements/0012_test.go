package requirements

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func Test0012_1(t *testing.T) {
	cases{
		{"a check that takes 1.5 s, with `runBudgetMs` left at 1000, then set to 20000", func(t *testing.T) {
			t.Parallel()
			slow := with(localCheck("pause", passing), map[string]string{"checks/fitness-check-pause": pauseCheck("1.5")})
			repo := example(t, "happyRepo", slow)
			// The example gives the suite's roomy budget, so this Given takes it back out.
			commit(t, repo, map[string]string{".fitnessrc.json": slow[".fitnessrc.json"]}, "chore(config): keep the default budget")
			out, code := fitness(t, repo, nil, "--policy=external", "--checks=pause")
			sees(t, out, code, 1, "fitness run budget: the run took", "over its 1000 ms budget (runBudgetMs in .fitnessrc.json)",
				"so every change gets judged at once", "Next: run fitness --json=run.json, then fitness perf run.json, and make the slowest check faster", "never raise runBudgetMs to pass")
			roomy := with(slow, map[string]string{".fitnessrc.json": `{"localChecks": "checks", "runBudgetMs": 20000}` + "\n"})
			out, code = fitness(t, example(t, "happyRepo", roomy), nil, "--policy=external", "--checks=pause")
			sees(t, out, code, 0)
			if strings.Contains(out, "fitness run budget") {
				t.Errorf("a run inside its budget must not fail it:\n%s", out)
			}
		}},
	}.run(t)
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

// pauseCheck is a local check named pause that waits seconds, then passes.
func pauseCheck(seconds string) string {
	return "#!/bin/sh\n[ \"$1\" = --describe ] && { echo '{\"name\": \"pause\"}'; exit 0; }\nsleep " + seconds + "\necho '" + passing + "'\n"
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
		{"the same 1.5 s check with `runBudgetMs` at 1000, in a CI job and in a terminal, each writing `--json`", func(t *testing.T) {
			t.Parallel()
			slow := with(localCheck("pause", passing), map[string]string{"checks/fitness-check-pause": pauseCheck("1.5")})
			for _, env := range [][]string{{"CI=true"}, {"GITHUB_ACTIONS=true"}, nil} {
				repo := example(t, "happyRepo", slow)
				commit(t, repo, map[string]string{".fitnessrc.json": slow[".fitnessrc.json"]}, "chore(config): keep the default budget")
				record := filepath.Join(t.TempDir(), "fitness.json")
				out, code := fitness(t, repo, env, "--policy=external", "--checks=pause", "--json="+record)
				if env == nil {
					sees(t, out, code, 1, "over its 1000 ms budget")
				} else {
					sees(t, out, code, 0, "fitness: the run took", "against its 1000 ms budget", "CI records it and fails nothing")
				}
				var report perfReport
				raw, err := os.ReadFile(record)
				mustDo(t, err)
				mustDo(t, json.Unmarshal(raw, &report))
				if report.RunMs < 1500 {
					t.Errorf("with %v the report must record the run's wall time as runMs, got %d", env, report.RunMs)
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

func Test0012_6(t *testing.T) {
	cases{
		{"a test runner that takes 3 s beside a fast check, with `runBudgetMs` at 1400", func(t *testing.T) {
			t.Parallel()
			// 1400 ms leaves a loaded machine room to start, so only the runner's time could pass it.
			suite := map[string]string{
				".fitnessrc.json":            `{"localChecks": "checks", "runBudgetMs": 1400}` + "\n",
				"checks/fitness-check-suite": suiteCheck("3"),
				"checks/fitness-check-pause": pauseCheck("0"),
			}
			repo := example(t, "happyRepo", suite)
			out, code := fitness(t, repo, nil, "--policy=external", "--checks=suite,pause")
			sees(t, out, code, 0, "fitness: the test runners took", "which runBudgetMs in .fitnessrc.json leaves out")
			if strings.Contains(out, "fitness run budget") {
				t.Errorf("a slow test runner failed the run budget:\n%s", out)
			}
		}},
	}.run(t)
}

// suiteCheck is a test runner that passes after seconds.
func suiteCheck(seconds string) string {
	return "#!/bin/sh\n[ \"$1\" = --describe ] && { echo '{\"name\": \"suite\", \"stage\": \"tests\"}'; exit 0; }\nsleep " + seconds + "\necho '" + passing + "'\n"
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

// toolCallsCheck is a repo whose Go check, built cold on this checkout's
// SDK, runs toolCalls busy shell loops through checkkit.Exec and passes.
// A fresh folder in its source keeps it from reusing an older SDK's build.
func toolCallsCheck(t *testing.T) map[string]string {
	t.Helper()
	sdk, err := filepath.Abs("..")
	mustDo(t, err)
	return map[string]string{
		"fitness/go.mod": "module example.com/repo/fitness\n\ngo 1.26\n\nrequire github.com/may-journal/fitness-runner/go v0.0.0\n\n" +
			"replace github.com/may-journal/fitness-runner/go => " + sdk + "\n",
		"fitness/tool-calls/README.md": "# Tool calls\n\nSpends its time in tool calls, and passes.\n",
		"fitness/tool-calls/main.go": "// Package main spends its time in tool calls, built from " + t.TempDir() + ".\npackage main\n\n" +
			"import (\n\t\"os/exec\"\n\n\t\"github.com/may-journal/fitness-runner/go/check\"\n\t\"github.com/may-journal/fitness-runner/go/pkg/checkkit\"\n)\n\n" +
			"var rule = check.Check{Run: func(*check.Context) (check.Result, error) {\n" +
			fmt.Sprintf("\tfor range %d {\n", toolCalls) +
			"\t\tif o := checkkit.Exec(exec.Command(\"sh\", \"-c\", \"i=0; while [ $i -lt 100000 ]; do i=$((i+1)); done\")); o.Err != nil {\n" +
			"\t\t\treturn check.Result{}, o.Err\n\t\t}\n\t}\n" +
			"\treturn check.Pass(0), nil\n}}\n\n" +
			"func main() { check.Main(rule) }\n",
	}
}
