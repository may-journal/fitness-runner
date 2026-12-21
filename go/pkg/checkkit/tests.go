package checkkit

import (
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// TestRun is one test a test runner ran: how long it took, and how many use
// cases it ran. The runner holds each test to its own budget.
type TestRun struct {
	// Name is the test's name as the tool printed it.
	Name string `json:"name"`
	// Ms is the test's wall time in milliseconds.
	Ms float64 `json:"ms"`
	// UseCases counts the cases the test ran, which is 1 for a test with no
	// parameters.
	UseCases int `json:"useCases"`
}

// testRuns holds every test the tools of this process timed, in the order
// they ended. Only a test runner turns recording on, so no other check reads
// its tools' output for tests.
var testRuns struct {
	sync.Mutex
	on   bool
	list []TestRun
}

// recordTestsOf turns on recording of the tests that tools time when c is a
// test runner.
func recordTestsOf(c Check) {
	if StageOf(c.Describe) == StageTests {
		testRuns.Lock()
		testRuns.on = true
		testRuns.Unlock()
	}
}

// repoTextTools print a repo's or GitHub's own text, so a line there that
// reads like a test's result is none.
var repoTextTools = []string{"git", "gh"}

// recordTests keeps the tests a tool's output times, when recording is on.
func recordTests(tool, output string) {
	testRuns.Lock()
	on := testRuns.on
	testRuns.Unlock()
	if !on || slices.Contains(repoTextTools, filepath.Base(tool)) {
		return
	}
	found := TestsIn(output)
	testRuns.Lock()
	testRuns.list = append(testRuns.list, found...)
	testRuns.Unlock()
}

// Tests lists every test the tools this process ran through Exec or
// ExecCombined timed in their output, in the order they ended.
func Tests() []TestRun {
	testRuns.Lock()
	defer testRuns.Unlock()
	return slices.Clone(testRuns.list)
}

// withTests adds to result the tests its process timed, when c is a test
// runner that listed none itself. A run gives a bundle's process one test
// runner at most, so the tests are c's.
func withTests(c Check, result Result) Result {
	if StageOf(c.Describe) == StageTests && result.Tests == nil {
		result.Tests = Tests()
	}
	return result
}

// Each pattern matches the line one tool prints as a test ends. Its groups
// are named test, cases, seconds and ms.
var testLines = []*regexp.Regexp{
	// Swift Testing: Test test0004_3(_:) with 9 test cases passed after 2.205 seconds.
	regexp.MustCompile(`^\W*Test (?P<test>"[^"]+"|(?:\x60[^\x60]+\x60|[^\s"\x60]+)\([^)]*\))(?: with (?P<cases>\d+) test cases?)? (?:passed|failed) after (?P<seconds>[\d.]+) seconds`),
	// XCTest: Test Case '-[AppTests.GridTests test0001_1]' passed (0.310 seconds).
	regexp.MustCompile(`^Test [Cc]ase '(?P<test>[^']+)' (?:passed|failed)(?: on '[^']*')? \((?P<seconds>[\d.]+) seconds\)`),
	// go test -v: --- PASS: Test0012_1 (0.12s), with the cases it ran by t.Run indented below.
	regexp.MustCompile(`^\s*--- (?:PASS|FAIL): (?P<test>\S+) \((?P<seconds>[\d.]+)s\)`),
	// Vitest's verbose reporter, after its mark: tests/sum.test.ts > adds two numbers 3ms
	regexp.MustCompile(`^\s*[✓×] (?:\|[^|]+\| )?(?P<test>\S+ > .+) (?P<ms>\d+)ms\b`),
}

// goRun opens each test in go test's verbose output. Without it, go test
// prints only what failed, so a test's passing cases would go uncounted.
const goRun = "=== RUN "

// goResult marks the line go test prints as a test ends.
const goResult = "--- "

// colors matches the terminal color codes a tool puts around its words.
var colors = regexp.MustCompile("\x1b\\[[0-9;]*m")

// TestsIn lists the tests that output times, as Swift Testing, XCTest,
// go test -v and Vitest's verbose reporter print them. Output with no time
// for each test gives none.
func TestsIn(output string) []TestRun {
	verbose := strings.Contains(output, goRun)
	var found []TestRun
	for _, line := range strings.Split(output, "\n") {
		if !verbose && strings.HasPrefix(strings.TrimSpace(line), goResult) {
			continue
		}
		if t, ok := testIn(strings.TrimRight(colors.ReplaceAllString(line, ""), " \r")); ok {
			found = append(found, t)
		}
	}
	return foldCases(found)
}

// testIn reads the test a line times.
func testIn(line string) (TestRun, bool) {
	for _, pattern := range testLines {
		if m := pattern.FindStringSubmatch(line); m != nil {
			return testOf(pattern.SubexpNames(), m), true
		}
	}
	return TestRun{}, false
}

// testOf builds the test that the named groups of one match give.
func testOf(names, groups []string) TestRun {
	got := map[string]string{}
	for i, name := range names {
		got[name] = groups[i]
	}
	// Each pattern matches only numbers here, and a group left out reads 0.
	seconds, _ := strconv.ParseFloat(got["seconds"], 64)
	ms, _ := strconv.ParseFloat(got["ms"], 64)
	cases, _ := strconv.Atoi(got["cases"])
	return TestRun{Name: got["test"], Ms: math.Round(seconds*1000) + ms, UseCases: max(cases, 1)}
}

// foldCases makes the cases a go test ran by t.Run the use cases of that
// test. go test leaves parallel cases out of the test's own time, so a test
// takes at least as long as its slowest case.
func foldCases(runs []TestRun) []TestRun {
	var tests []TestRun
	for i, t := range runs {
		if i+1 < len(runs) && under(t.Name, runs[i+1].Name) {
			t.UseCases = 0 // each case below counts itself
		}
		tests = withCase(tests, t)
	}
	return tests
}

// withCase folds t into the last of tests when t is a case of it, else adds
// t.
func withCase(tests []TestRun, t TestRun) []TestRun {
	if len(tests) == 0 || !under(tests[len(tests)-1].Name, t.Name) {
		return append(tests, t)
	}
	top := &tests[len(tests)-1]
	top.Ms = max(top.Ms, t.Ms)
	top.UseCases += t.UseCases
	return tests
}

// under reports whether name is a case the go test above ran by t.Run.
func under(above, name string) bool {
	return strings.HasPrefix(above, "Test") && strings.HasPrefix(name, above+"/")
}
