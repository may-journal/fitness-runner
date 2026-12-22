// cspell:ignore endgroup
package requirements

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func Test0017_1(t *testing.T) {
	cases{
		{"the requirement tests and their recorded seconds, dealt into two shards", func(t *testing.T) {
			t.Parallel()
			names := requirementTestNames(t)
			dealt := dealShards(t, "../..", append(names, "TestNoRecordYet"))
			parallel, mean := recordedTimes(t)
			fast, slow := shardEnds(t, dealt, names, parallel)
			if slow > 1.2*fast {
				t.Errorf("the slowest shard ends after %.0f s, more than 20%% past the fastest's %.0f s", slow, fast)
			}
			if math.Abs(dealt["TestNoRecordYet"].seconds-mean) > 0.01 {
				t.Errorf("a test with no row weighs %.3f s, want the mean %.3f s", dealt["TestNoRecordYet"].seconds, mean)
			}
		}},
		{"a test whose longest case outlasts nine others' share of the cases run at once", func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			script, err := os.ReadFile("../../tests/requirements-shard.sh")
			mustDo(t, err)
			rows, names := "parallel\t15\nTestLong\t200\t120\n", []string{"TestLong"}
			for i := range 9 {
				name := fmt.Sprintf("TestShort%d", i)
				rows, names = rows+name+"\t180\t30\n", append(names, name)
			}
			write(t, root, map[string]string{"tests/requirements-shard.sh": string(script), "tests/requirement-times.tsv": rows})
			dealt := dealShards(t, root, names)
			for _, name := range names[1:] {
				if dealt[name].shard == dealt["TestLong"].shard {
					t.Errorf("%s shares the long test's shard %s, want the long test alone", name, dealt[name].shard)
				}
			}
		}},
	}.run(t)
}

func Test0017_2(t *testing.T) {
	cases{
		{"a CI shard where one test passes and one fails", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			events := strings.Join([]string{
				`{"Action":"run","Package":"p","Test":"TestPasses"}`,
				`{"Action":"output","Package":"p","Test":"TestPasses/a_case","Output":"quiet passing line\n"}`,
				`{"Action":"pass","Package":"p","Test":"TestPasses/a_case","Elapsed":1.25}`,
				`{"Action":"pass","Package":"p","Test":"TestPasses/another","Elapsed":2}`,
				`{"Action":"pass","Package":"p","Test":"TestPasses","Elapsed":9}`,
				`{"Action":"output","Package":"p","Test":"TestFails","Output":"loud failing line\n"}`,
				`{"Action":"fail","Package":"p","Test":"TestFails","Elapsed":0.5}`,
				`{"Action":"output","Package":"p","Output":"FAIL\tp\t3.2s\n"}`,
				`{"Action":"fail","Package":"p","Elapsed":3.2}`,
			}, "\n")
			writeTools(t, dir, map[string]string{
				"out/fitness-install-1.2.3-linux-amd64": tool("installer"),
				"tests/requirements-shard.sh":           "cat <<'EVENTS'\n" + events + "\nEVENTS\nexit 1\n",
			})
			run := runFitnessCI(t, ciStep{file: "distribution.yml", command: "run-requirement-shard", dir: dir, env: []string{"PLATFORM=linux-amd64", "SHARD=1"}})
			sees(t, run.out, run.code, 1, "loud failing line", "FAIL\tp\t3.2s", "requirement-time\tTestFails\t0.50\t0.50", "requirement-time\tTestPasses\t3.25\t2.00", "requirement-wall\t3.20")
			if strings.Contains(run.out, "quiet passing line") {
				t.Errorf("a passing test's output printed:\n%s", run.out)
			}
		}},
	}.run(t)
}

func Test0017_3(t *testing.T) {
	cases{
		{"two shard logs read back over recorded seconds", func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			script, err := os.ReadFile("../../scripts/requirement-times.sh")
			mustDo(t, err)
			write(t, dir, map[string]string{
				"scripts/requirement-times.sh": string(script),
				"tests/requirement-times.tsv":  "# old\nTestKept\t7\t2\nTestSlower\t1\t1\nparallel\t3.0\n",
				"shard-1.log":                  "p\t2026-12-16T19:11:07Z ##[group]Requirement test times\np\t2026-12-16T19:11:07Z requirement-time\tTestSlower\t6.00\t2.10\nrequirement-wall\t1.50\n##[endgroup]\n",
				"shard-2.log":                  "    0017_test.go:9: output is missing \"requirement-time\tTestPrinted\t9.00\t9.00\"\n::group::Requirement test times\nrequirement-time\tTestSlower\t4.60\t0.90\nrequirement-time\tTestNew\t0.20\t0.20\nrequirement-wall\t4.80\n::endgroup::\nok\tp\t3s\n",
			})
			out, err := exec.Command("sh", filepath.Join(dir, "scripts", "requirement-times.sh"), filepath.Join(dir, "shard-1.log"), filepath.Join(dir, "shard-2.log")).CombinedOutput()
			mustDo(t, err)
			got, err := os.ReadFile(filepath.Join(dir, "tests", "requirement-times.tsv"))
			mustDo(t, err)
			// Shard 1 ran 6 s of cases in 1.5 s, all TestSlower's. With its 4.6 s
			// of shard 2's 4.8 s, its mean share is 3 s.
			if _, rows, _ := strings.Cut(string(got), "\n"); rows != "TestKept\t7\t2\nTestNew\t0\t0\nTestSlower\t3\t2\nparallel\t1.0\n" {
				t.Errorf("the times file holds:\n%s\nwant TestKept 7 2, TestNew 0 0, TestSlower 3 2 and parallel 1.0 (%s)", got, out)
			}
		}},
	}.run(t)
}

// dealtTest is the shard a test is dealt into, the seconds it weighs there
// and its longest case's.
type dealtTest struct {
	shard         string
	seconds, span float64
}

// dealShards deals names into two shards as CI does, with root's
// tests/requirements-shard.sh and recorded seconds.
func dealShards(t *testing.T, root string, names []string) map[string]dealtTest {
	t.Helper()
	cmd := exec.Command("sh", filepath.Join(root, "tests", "requirements-shard.sh"), "deal", "2")
	cmd.Stdin = strings.NewReader(strings.Join(names, "\n") + "\n")
	out, err := cmd.Output()
	mustDo(t, err)
	dealt := map[string]dealtTest{}
	for line := range strings.Lines(string(out)) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != 4 {
			t.Fatalf("a dealt line %q is not shard, seconds, longest case and name", line)
		}
		dealt[f[3]] = dealtTest{f[0], number(t, f[1]), number(t, f[2])}
	}
	if len(dealt) != len(names) || len(strings.Split(strings.TrimSpace(string(out)), "\n")) != len(names) {
		t.Errorf("dealt %d tests:\n%s\nwant each of %d once", len(dealt), out, len(names))
	}
	return dealt
}

// number is text as a float, failing the test when it is none.
func number(t *testing.T, text string) float64 {
	t.Helper()
	n, err := strconv.ParseFloat(text, 64)
	mustDo(t, err)
	return n
}

// shardEnds is when the fastest and the slowest of two shards end. Each ends
// after its seconds over the parallel row, or after its longest case.
func shardEnds(t *testing.T, dealt map[string]dealtTest, names []string, parallel float64) (fast, slow float64) {
	t.Helper()
	load, longest := map[string]float64{}, map[string]float64{}
	for _, name := range names {
		d, ok := dealt[name]
		if !ok {
			t.Errorf("%s runs in no shard", name)
		}
		load[d.shard] += d.seconds
		longest[d.shard] = max(longest[d.shard], d.span)
	}
	one, two := max(load["1"]/parallel, longest["1"]), max(load["2"]/parallel, longest["2"])
	return min(one, two), max(one, two)
}

// requirementTestNames is each root test of the suite, the root's and each
// language package's, as `go test -list` names them.
func requirementTestNames(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	mustDo(t, err)
	langs, err := filepath.Glob("../pkg/lang/*/requirements/*_test.go")
	mustDo(t, err)
	root := regexp.MustCompile(`(?m)^func (Test\w+)\(t \*testing\.T\)`)
	var names []string
	for _, file := range append(files, langs...) {
		raw, err := os.ReadFile(file)
		mustDo(t, err)
		for _, m := range root.FindAllStringSubmatch(string(raw), -1) {
			names = append(names, m[1])
		}
	}
	slices.Sort(names)
	if names = slices.Compact(names); len(names) < 30 {
		t.Fatalf("want the suite's root tests, found %d", len(names))
	}
	return names
}

// recordedTimes is tests/requirement-times.tsv's parallel row and the mean of
// its tests' seconds.
func recordedTimes(t *testing.T) (parallel, mean float64) {
	t.Helper()
	rows := timesRows(t)
	sum, tests := 0.0, 0
	for name, f := range rows {
		if strings.HasPrefix(name, "Test") {
			sum += number(t, f[0])
			tests++
		}
	}
	if tests == 0 || len(rows["parallel"]) != 1 {
		t.Fatalf("tests/requirement-times.tsv records %d tests and parallel %q", tests, rows["parallel"])
	}
	return number(t, rows["parallel"][0]), sum / float64(tests)
}

// timesRows is each row of tests/requirement-times.tsv by its first field.
func timesRows(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile("../../tests/requirement-times.tsv")
	mustDo(t, err)
	rows := map[string][]string{}
	for line := range strings.Lines(string(raw)) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		rows[f[0]] = f[1:]
	}
	return rows
}
