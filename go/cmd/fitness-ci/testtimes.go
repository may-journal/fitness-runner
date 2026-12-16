// cspell:ignore endgroup
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// testEvent is one line of `go test -json`.
type testEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
	Elapsed float64
}

// testTime is the seconds one root test's cases took together and its
// longest case's, its name as -run matches it.
type testTime struct {
	Name          string
	Seconds, Span float64
}

// shardTimes is each root test's seconds and the longest a package ran, the
// shard's wall time.
type shardTimes struct {
	Tests []testTime
	Wall  float64
}

// rootTest is the held output and timing of one root test in one package.
type rootTest struct {
	name                string
	output              strings.Builder
	own, cases, longest float64
	hasCases            bool
	done                bool
}

// testLog turns `go test -json` into what a plain `go test` run prints.
type testLog struct {
	w     io.Writer
	roots map[string]*rootTest
	order []string
	wall  float64
}

// quietTestEvents prints `go test -json` from r to w as a plain `go test`
// run does, and returns each root test's seconds summed across packages.
func quietTestEvents(r io.Reader, w io.Writer) shardTimes {
	l := &testLog{w: w, roots: map[string]*rootTest{}}
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for lines.Scan() {
		l.line(lines.Bytes())
	}
	// A line past the buffer stops the scan. The rest passes through, so the
	// tests never block on a full pipe.
	if err := lines.Err(); err != nil {
		fmt.Fprintf(w, "run-requirement-shard: %v; the rest of the output follows as it is\n", err)
		io.Copy(w, r)
	}
	return l.finish()
}

// line prints a package line or a line that is no test event at once, and
// holds a test's output for its root.
func (l *testLog) line(raw []byte) {
	var e testEvent
	if json.Unmarshal(raw, &e) != nil || e.Action == "" {
		fmt.Fprintln(l.w, string(raw))
		return
	}
	if e.Test == "" {
		fmt.Fprint(l.w, e.Output)
		l.wall = max(l.wall, e.Elapsed)
		return
	}
	l.root(e).add(l.w, e)
}

// root is the root test e belongs to, made on its first event.
func (l *testLog) root(e testEvent) *rootTest {
	name, _, _ := strings.Cut(e.Test, "/")
	key := e.Package + " " + name
	if l.roots[key] == nil {
		l.roots[key] = &rootTest{name: name}
		l.order = append(l.order, key)
	}
	return l.roots[key]
}

// ended is the actions that end a test, each with its elapsed seconds.
var ended = map[string]bool{"pass": true, "fail": true, "skip": true}

// add holds e's output and times it, and a failed root prints what it held.
func (r *rootTest) add(w io.Writer, e testEvent) {
	r.output.WriteString(e.Output)
	if !ended[e.Action] {
		return
	}
	switch strings.Count(e.Test, "/") {
	case 0:
		r.end(w, e)
	case 1:
		// A parallel root reports no time of its own, so its cases time it.
		r.cases += e.Elapsed
		r.longest = max(r.longest, e.Elapsed)
		r.hasCases = true
	}
}

// end records the root's own seconds and prints its output when it failed.
func (r *rootTest) end(w io.Writer, e testEvent) {
	r.own, r.done = e.Elapsed, true
	if e.Action == "fail" {
		fmt.Fprint(w, r.output.String())
	}
	r.output.Reset()
}

// seconds is what the root weighs when CI deals the shards, and its longest
// case, which no shard can finish before.
func (r *rootTest) seconds() (work, span float64) {
	if r.hasCases {
		return r.cases, r.longest
	}
	return r.own, r.own
}

// finish prints the output of each root that never ended, as a timeout
// leaves it, and returns the roots' seconds by name.
func (l *testLog) finish() shardTimes {
	work, span := map[string]float64{}, map[string]float64{}
	for _, key := range l.order {
		root := l.roots[key]
		if !root.done {
			fmt.Fprint(l.w, root.output.String())
		}
		w, s := root.seconds()
		work[root.name] += w
		span[root.name] = max(span[root.name], s)
	}
	times := shardTimes{Wall: l.wall}
	for _, name := range slices.Sorted(maps.Keys(work)) {
		times.Tests = append(times.Tests, testTime{name, work[name], span[name]})
	}
	return times
}

// printTestTimes prints a folded group of a `requirement-time` line per root
// test and the shard's `requirement-wall`. scripts/requirement-times.sh reads them back.
func printTestTimes(w io.Writer, times shardTimes) {
	if len(times.Tests) == 0 {
		return
	}
	fmt.Fprintln(w, "::group::Requirement test times")
	for _, t := range times.Tests {
		fmt.Fprintf(w, "requirement-time\t%s\t%.2f\t%.2f\n", t.Name, t.Seconds, t.Span)
	}
	fmt.Fprintf(w, "requirement-wall\t%.2f\n", times.Wall)
	fmt.Fprintln(w, "::endgroup::")
}
