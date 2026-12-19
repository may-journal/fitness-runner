package requirements

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func Test0019_1(t *testing.T) {
	t.Run("0019.1.1 a repo whose history holds a fix PR with the PR that caused it", func(t *testing.T) {
		t.Parallel()
		repo := bugHistory(t)
		set := filepath.Join(t.TempDir(), "set.json")
		out, code := bugSet(t, repo, nil, "", "build", "--set="+set)
		sees(t, out, code, 0, "1 fix and revert PRs: 1 candidate, 0 verified, 0 dropped.")
		hasPair(t, set, bugPair{Fix: 3, Cause: 2, Kind: "fix", Status: "candidate"})
		if status := gitOutput(t, repo, "status", "--porcelain", "--untracked-files=all"); status != "" {
			t.Errorf("want build to write nothing into the repo, got:\n%s", status)
		}
	})
	t.Run("0019.1.2 the same repo after I mark the pair verified", func(t *testing.T) {
		t.Parallel()
		repo := bugHistory(t)
		set := filepath.Join(t.TempDir(), "set.json")
		bugSet(t, repo, nil, "", "build", "--set="+set)
		out, code := bugSet(t, repo, nil, markVerified, "mark", "--set="+set)
		sees(t, out, code, 0, "0 candidate, 1 verified, 0 dropped.")
		out, code = bugSet(t, repo, nil, "", "build", "--set="+set)
		sees(t, out, code, 0, "1 fix and revert PRs: 0 candidate, 1 verified, 0 dropped.")
		hasPair(t, set, bugPair{Fix: 3, Cause: 2, Kind: "fix", Status: "verified", Note: "cause tripled instead of doubling"})
	})
	t.Run("0019.1.3 the same repo with a fix whose cause the build did not find", func(t *testing.T) {
		t.Parallel()
		repo := bugHistory(t)
		commit(t, repo, map[string]string{"half.go": "package calc\n\n// Half halves a.\nfunc Half(a int) int { return a / 2 }\n"}, "fix(calc): halve numbers (#4)")
		set := filepath.Join(t.TempDir(), "set.json")
		out, code := bugSet(t, repo, nil, "", "build", "--set="+set)
		sees(t, out, code, 0, "2 fix and revert PRs: 1 candidate, 0 verified, 1 dropped.")
		out, code = bugSet(t, repo, nil, "4\tverified\t\tlooks right\n", "mark", "--set="+set)
		sees(t, out, code, 1, "fix 4: a verified pair needs the causing commit in its third field")
	})
}

func Test0019_2(t *testing.T) {
	t.Run("0019.2.1 a verified bug set with a fitness build", func(t *testing.T) {
		t.Parallel()
		repo := bugHistory(t)
		set := filepath.Join(t.TempDir(), "set.json")
		bugSet(t, repo, nil, "", "build", "--set="+set)
		bugSet(t, repo, nil, markVerified, "mark", "--set="+set)
		rp := standIn(t, map[string][]response{"fitness": {
			{Match: []string{"--file=calc.go"}, Times: 1, Stdout: fitnessReport("failed", "failed"), Exit: 1},
			{Match: []string{"--file=calc.go"}, Stdout: fitnessReport("passed", "failed"), Exit: 1},
		}})
		scoreFile := filepath.Join(t.TempDir(), "score.json")
		out, code := bugSet(t, repo, rp.env, "", "score", "--fitness=fitness", "--label=test", "--set="+set, "--out="+scoreFile)
		sees(t, out, code, 0, "1 bugs: checks caught 1, fix tests caught 1, 0 not scored.")
		hasScore(t, scoreFile, bugScore{
			Fitness: "test", Bugs: 1, Caught: 1, TestsCaught: 1,
			Checks: []checkScore{
				{Check: "new-check", Caught: 1, Failed: 1, Fixes: []int{3}},
				{Check: "old-check", Caught: 0, Failed: 1, Fixes: []int{}},
			},
			Results: []pairScore{{Fix: 3, Cause: 2, Failed: []string{"new-check", "old-check"}, Caught: []string{"new-check"}, FixTests: "fail"}},
		})
		if status := gitOutput(t, repo, "status", "--porcelain", "--untracked-files=all"); status != "" {
			t.Errorf("want score to write nothing into the repo, got:\n%s", status)
		}
	})
	t.Run("0019.2.2 the same set with a fitness that cannot judge the pair", func(t *testing.T) {
		t.Parallel()
		repo := bugHistory(t)
		set := filepath.Join(t.TempDir(), "set.json")
		bugSet(t, repo, nil, "", "build", "--set="+set)
		bugSet(t, repo, nil, markVerified, "mark", "--set="+set)
		why := `fitness setup: unknown check "odd[{name},{more}]"`
		rp := standIn(t, map[string][]response{"fitness": {{Match: []string{"--file=calc.go"}, Stderr: why + "\n", Exit: 2}}})
		scoreFile := filepath.Join(t.TempDir(), "score.json")
		out, code := bugSet(t, repo, rp.env, "", "score", "--fitness=fitness", "--label=test", "--set="+set, "--out="+scoreFile)
		sees(t, out, code, 0, "0 bugs: checks caught 0, fix tests caught 0, 1 not scored.")
		hasScore(t, scoreFile, bugScore{
			Fitness: "test", NotScored: 1, Checks: []checkScore{},
			Results: []pairScore{{Fix: 3, Cause: 2, Failed: []string{}, Caught: []string{}}},
		})
		if file := fiFile(t, scoreFile); !strings.Contains(file, strings.ReplaceAll(why, `"`, `\"`)+`"}`) {
			t.Errorf("want the pair's result to keep why fitness failed, whole:\n%s", file)
		}
	})
}

func Test0019_5(t *testing.T) {
	cases{
		{"a repo whose history holds 20 fix PRs", func(t *testing.T) {
			t.Parallel()
			repo := fixHistory(t, 20)
			out, code := bugSet(t, repo, nil, "", "qualify")
			sees(t, out, code, 0, "20 fix and revert PRs: enough for a bug set, which needs 20.")
			out, code = bugSet(t, repo, nil, "", "build", "--set="+filepath.Join(t.TempDir(), "set.json"))
			sees(t, out, code, 0, "20 fix and revert PRs: 20 candidate, 0 verified, 0 dropped.")
		}},
	}.run(t)
}

func Test0019_6(t *testing.T) {
	cases{
		{"a repo whose history holds 19 fix PRs", func(t *testing.T) {
			t.Parallel()
			out, code := bugSet(t, fixHistory(t, 19), nil, "", "qualify")
			sees(t, out, code, 1, "19 fix and revert PRs: a bug set needs 20.", "too few fix and revert PRs for a bug set")
		}},
	}.run(t)
}

func Test0019_7(t *testing.T) {
	t.Run("0019.7.1 the scores of two repos' bug sets", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		first := scoreOf(t, dir, "first", bugScore{Fitness: "v1", Bugs: 2, Caught: 1, TestsCaught: 1, Checks: []checkScore{{Check: "cspell", Caught: 1, Failed: 2, Fixes: []int{41}}}})
		second := scoreOf(t, dir, "second", bugScore{Fitness: "v1", Bugs: 3, Caught: 2, NotScored: 1, Checks: []checkScore{{Check: "cspell", Caught: 1, Failed: 1, Fixes: []int{7}}, {Check: "go-vet", Caught: 1, Failed: 1, Fixes: []int{9}}}})
		out, code := bugSet(t, dir, nil, "", "rollup", first, second)
		sees(t, out, code, 0)
		var got rolledUp
		mustDo(t, json.Unmarshal([]byte(out), &got))
		want := rolledUp{Version: 1, Fitness: "v1", Sets: 2, Bugs: 5, Caught: 3, TestsCaught: 1, NotScored: 1, Checks: []rolledCheck{{"cspell", 2, 2, 3}, {"go-vet", 1, 1, 1}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("want the rollup\n%+v\ngot\n%+v", want, got)
		}
		for _, private := range []string{"41", "first", "second", "fixes", "results"} {
			if strings.Contains(out, private) {
				t.Errorf("a rollup must name no repo, PR or commit, but it holds %q:\n%s", private, out)
			}
		}
	})
	t.Run("0019.7.2 the scores of two fitness builds", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		first := scoreOf(t, dir, "first", bugScore{Fitness: "v1", Bugs: 1})
		second := scoreOf(t, dir, "second", bugScore{Fitness: "v2", Bugs: 1})
		out, code := bugSet(t, dir, nil, "", "rollup", first, second)
		sees(t, out, code, 1, "scores fitness v2, but "+first+" scores v1; roll up one build at a time")
	})
}

// rolledUp is the rollup's JSON.
type rolledUp struct {
	Version                                    int
	Fitness                                    string
	Sets, Bugs, Caught, TestsCaught, NotScored int
	Checks                                     []rolledCheck
}

// rolledCheck is one check in the rollup.
type rolledCheck struct {
	Check                string
	Sets, Caught, Failed int
}

// fixHistory is a repo where PR 1 writes n lines and each of n fix PRs
// changes one of them.
func fixHistory(t *testing.T, n int) string {
	t.Helper()
	repo := t.TempDir()
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	commit(t, repo, map[string]string{"lines.go": strings.Join(lines, "\n") + "\n"}, "feat(lines): write lines (#1)")
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d fixed", i)
		commit(t, repo, map[string]string{"lines.go": strings.Join(lines, "\n") + "\n"}, fmt.Sprintf("fix(lines): fix line %d (#%d)", i, i+2))
	}
	return repo
}

// scoreOf writes score as dir/name.json and returns its path.
func scoreOf(t *testing.T, dir, name string, score bugScore) string {
	t.Helper()
	path := filepath.Join(dir, name+".json")
	data, err := json.Marshal(struct {
		Version int
		bugScore
	}{1, score})
	mustDo(t, err)
	mustDo(t, os.WriteFile(path, data, 0o644))
	return path
}

func Test0019_3(t *testing.T) {
	cases{
		{"the script", func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile("../../scripts/bug-set.sh")
			mustDo(t, err)
			header, _, _ := strings.Cut(string(data), "set -eu")
			for _, want := range []string{"sh scripts/bug-set.sh qualify", "sh scripts/bug-set.sh build", "sh scripts/bug-set.sh mark", "sh scripts/bug-set.sh score", "sh scripts/bug-set.sh rollup", "--repo", "--label", "--test", "--timeout"} {
				if !strings.Contains(header, want) {
					t.Errorf("want the header to name %q:\n%s", want, header)
				}
			}
		}},
	}.run(t)
}

func Test0019_4(t *testing.T) {
	t.Run("0019.4.1.1 any subcommand in a repo whose .fitnessrc.json sets bugSet.enabled to false", func(t *testing.T) {
		t.Parallel()
		repo := bugHistory(t)
		mustDo(t, os.WriteFile(filepath.Join(repo, ".fitnessrc.json"), []byte(`{"bugSet": {"enabled": false}}`), 0o644))
		for _, sub := range []string{"qualify", "build", "mark", "score", "rollup"} {
			out, code := bugSet(t, repo, nil, markVerified, sub, "--set="+filepath.Join(t.TempDir(), "set.json"), "--out="+filepath.Join(t.TempDir(), "score.json"))
			sees(t, out, code, 1, "bug sets are disabled in this repo; set bugSet.enabled to true in .fitnessrc.json, or remove it, to enable them")
			if lines := strings.Count(strings.TrimSpace(out), "\n"); lines != 0 {
				t.Errorf("want %s to stop with one line, got:\n%s", sub, out)
			}
		}
		if status := gitOutput(t, repo, "status", "--porcelain", "--untracked-files=all"); status != "?? .fitnessrc.json\n" {
			t.Errorf("want no bug set written, got:\n%s", status)
		}
	})
}

// markVerified marks fix 3 verified with its blamed cause and a note.
const markVerified = "3\tverified\t\tcause tripled instead of doubling\n"

// bugPair is the part of a bug set's pair the tests compare.
type bugPair struct {
	Fix, Cause         int
	Kind, Status, Note string
}

// bugScore is the score file, less its time of writing.
type bugScore struct {
	Fitness                              string
	Bugs, Caught, TestsCaught, NotScored int
	Checks                               []checkScore
	Results                              []pairScore
}

// checkScore is one check's entry in the score file.
type checkScore struct {
	Check          string
	Caught, Failed int
	Fixes          []int
}

// pairScore is one pair's entry in the score file.
type pairScore struct {
	Fix, Cause     int
	Failed, Caught []string
	FixTests       string
}

// bugHistory is a Go repo where PR 2 doubles by three and PR 3 fixes it with
// a test.
func bugHistory(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	add := "package calc\n\n// Add sums a and b.\nfunc Add(a, b int) int { return a + b }\n"
	double := add + "\n// Double doubles a.\nfunc Double(a int) int { return a * %s }\n"
	commit(t, repo, map[string]string{"go.mod": "module calc\n\ngo 1.26\n", "calc.go": add}, "feat(calc): add numbers (#1)")
	commit(t, repo, map[string]string{"calc.go": strings.Replace(double, "%s", "3", 1)}, "feat(calc): double numbers (#2)")
	commit(t, repo, map[string]string{
		"calc.go":      strings.Replace(double, "%s", "2", 1),
		"calc_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestDouble(t *testing.T) {\n\tif Double(2) != 4 {\n\t\tt.Fatal(Double(2))\n\t}\n}\n",
	}, "fix(calc): double by two (#3)")
	return repo
}

// bugSet runs scripts/bug-set.sh in repo with stdin and env added. It
// returns what the script printed and its exit code.
func bugSet(t *testing.T, repo string, env []string, stdin string, args ...string) (string, int) {
	t.Helper()
	script, err := filepath.Abs("../../scripts/bug-set.sh")
	mustDo(t, err)
	cmd := exec.Command("sh", append([]string{script}, args...)...)
	cmd.Dir, cmd.Env, cmd.Stdin = repo, append(os.Environ(), env...), strings.NewReader(stdin)
	out, _ := cmd.CombinedOutput()
	return string(out), cmd.ProcessState.ExitCode()
}

// hasPair fails unless the bug set at path holds only want.
func hasPair(t *testing.T, path string, want bugPair) {
	t.Helper()
	var set struct{ Bugs []bugPair }
	mustDo(t, json.Unmarshal([]byte(fiFile(t, path)), &set))
	if !reflect.DeepEqual(set.Bugs, []bugPair{want}) {
		t.Errorf("want the set to hold only %+v, got %+v", want, set.Bugs)
	}
}

// hasScore fails unless the score file holds want, with each check and
// each pair on a line of its own.
func hasScore(t *testing.T, path string, want bugScore) {
	t.Helper()
	var got bugScore
	file := fiFile(t, path)
	mustDo(t, json.Unmarshal([]byte(file), &got))
	if lines := strings.Count(file, "\n"); lines != 1+listLines(want.Checks)+listLines(want.Results) {
		t.Errorf("want a line per check and per pair, got %d lines:\n%s", lines, file)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("want the score\n%+v\ngot\n%+v", want, got)
	}
}

// listLines is how many line ends a list adds to a score file. It adds one
// per entry and one to open it, or none when it is empty.
func listLines[T any](entries []T) int {
	if len(entries) == 0 {
		return 0
	}
	return len(entries) + 1
}

// fitnessReport is a fitness JSON report where new-check and old-check end
// with the given statuses.
func fitnessReport(newCheck, oldCheck string) string {
	data, _ := json.Marshal(map[string]any{"ok": false, "checks": []map[string]any{
		{"name": "new-check", "status": newCheck}, {"name": "old-check", "status": oldCheck}, {"name": "idle-check", "status": "skipped"},
	}})
	return string(data)
}
