// Package boxes draws a `fitness --json` report as a static HTML diagram with
// one box per check.
//
// A box's area is its check's share of the chosen measure: runtime, binary size
// or error lines. A check may print several lines for one problem, so the last
// counts lines. Checks with nothing to measure sit in equal small boxes below.
//
// CI writes the page beside the report in each fitness-performance artifact,
// which `gh run download` fetches. It opens in any browser with no network.
package boxes

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// Report is the `fitness --json` record of one run: how long it took, how
// big the runner is, and each check's cost. CI keeps it as an artifact, so
// the trail of runs shows which checks slow down or grow.
type Report struct {
	// Start is when the run began to start its checks, where ElapsedMs
	// counts from.
	Start       time.Time `json:"start"`
	ElapsedMs   int64     `json:"elapsedMs"`
	RunnerBytes int64     `json:"runnerBytes"`
	Checks      []Check   `json:"checks"`
}

// Check is one check's cost: wall time, stage, whether its stage's total
// stopped it, files judged, binary size, and error lines reported.
type Check struct {
	Name         string `json:"name"`
	Ok           bool   `json:"ok"`
	Ms           int64  `json:"ms"`
	Stage        string `json:"stage"`
	TimedOut     bool   `json:"timedOut"`
	FilesChecked int    `json:"filesChecked"`
	BinaryBytes  int64  `json:"binaryBytes"`
	ErrorLines   int    `json:"errorLines"`
	// UseCases counts the use cases the check judged, and BudgetMs is the
	// most wall time they give it in a local run. A test runner has neither,
	// since each of its Tests has its own.
	UseCases int   `json:"useCases,omitempty"`
	BudgetMs int64 `json:"budgetMs,omitempty"`
	// Tests lists each test a test runner timed.
	Tests []Test `json:"tests,omitempty"`
	// Start and End are when the check's process started and ended, so the
	// run's checks can be drawn on one timeline. A check that never started
	// has neither.
	Start *time.Time `json:"start,omitempty"`
	End   *time.Time `json:"end,omitempty"`
	// ProcessorMs is the processor time, user plus system, the check's process
	// and the children it waited on spent. Load moves it far less than Ms,
	// so the speed gate compares it.
	ProcessorMs int64 `json:"cpuMs"`
	// OwnProcessorMs is ProcessorMs less the processor time of the
	// check's tool calls, which a check with no result never lists. A check
	// that waits on tools is judged on its own work.
	OwnProcessorMs int64 `json:"ownCpuMs"`
	// Calls lists each tool call the check made, as its result reported
	// them; their count is the list's length.
	Calls []checkkit.Call `json:"calls,omitempty"`
	// CallMs and CallProcessorMs total the calls' wall and processor time.
	CallMs          float64 `json:"callMs"`
	CallProcessorMs float64 `json:"callCpuMs"`
	// NotStarted marks a check the run never started. Its stage's total
	// ran out first, the deadline cut it, or its program would not start.
	NotStarted bool `json:"notStarted,omitempty"`
	// Reused and Cached mark a result the check says it did not judge in
	// this run. Either fails the run, as Unproven says.
	Reused bool `json:"reused,omitempty"`
	Cached bool `json:"cached,omitempty"`
	// Findings are a failed check's findings, so its page never needs the
	// check to run and fail the same way again.
	Findings []checkkit.Finding `json:"findings,omitempty"`
}

// Test is one test's time and use cases, and the most wall time they give it
// in a local run.
type Test struct {
	checkkit.TestRun
	BudgetMs int64 `json:"budgetMs"`
}

// Parse decodes a report, refusing JSON that holds no checks, since a
// diagram of nothing hides a broken run.
func Parse(data []byte) (Report, error) {
	var r Report
	if err := json.Unmarshal(data, &r); err != nil {
		return Report{}, fmt.Errorf("not a fitness --json report: %w", err)
	}
	if len(r.Checks) == 0 {
		return Report{}, errors.New("not a fitness --json report: it lists no checks")
	}
	return r, nil
}

// Unproven lists each check whose result the report does not prove its run
// judged, and why. A run judges every file afresh, so any of these fails it.
func (r Report) Unproven() []Doubt {
	var doubts []Doubt
	for _, c := range r.Checks {
		if why := c.Unproven(); why != "" {
			doubts = append(doubts, Doubt{Check: c.Name, Why: why})
		}
	}
	return doubts
}

// Doubt is one check a report cannot prove judged in its run, and why.
type Doubt struct {
	Check, Why string
}

// String reads as a sentence naming the check.
func (d Doubt) String() string { return d.Check + " " + d.Why }

// Unproven is why c's result is not one its run judged, or "".
func (c Check) Unproven() string {
	if c.Reused || c.Cached {
		return "is marked reused or cached, so it judged nothing in this run"
	}
	if c.NotStarted {
		return ""
	}
	return spanDoubt(c.Start, c.End)
}

// spanDoubt is why a process span from start to end is no real one, or "".
func spanDoubt(start, end *time.Time) string {
	if start == nil || end == nil {
		return "has no process start and end, so nothing shows it judged in this run"
	}
	if end.Before(*start) {
		return "ended before it started, so its span is no real process"
	}
	return ""
}

// measure is one way to size the boxes.
type measure struct {
	ID, Label, Empty string
	value            func(Check) int64
	format           func(int64) string
}

// measures are the diagram's three views, in the order the page offers them.
var measures = []measure{
	{ID: "time", Label: "Runtime", Empty: "took no measurable time", value: func(c Check) int64 { return c.Ms }, format: formatMs},
	{ID: "size", Label: "Binary size", Empty: "have no binary on disk", value: func(c Check) int64 { return c.BinaryBytes }, format: formatBytes},
	{ID: "errors", Label: "Error lines", Empty: "reported no error lines", value: func(c Check) int64 { return int64(c.ErrorLines) }, format: formatErrors},
}

// diagramWidth and diagramHeight give the layout the page's 16:10 shape, so
// boxes stay square on screen.
const diagramWidth, diagramHeight = 160.0, 100.0

// view is one measure laid out, a box per valued check plus equal small boxes
// below for checks with none.
type view struct {
	measure
	Boxes []box
	Zero  []box
}

// box is one check drawn in a view.
type box struct {
	Check
	Rect
	Value string
	// Labeled marks a box big enough to print its name inside.
	Labeled bool
}

// layoutView sizes every check by m, largest first.
func layoutView(checks []Check, m measure) view {
	sorted := slices.Clone(checks)
	slices.SortStableFunc(sorted, func(a, b Check) int { return cmp.Compare(m.value(b), m.value(a)) })
	v := view{measure: m}
	var values []float64
	for _, c := range sorted {
		if m.value(c) <= 0 {
			v.Zero = append(v.Zero, box{Check: c, Value: m.format(0)})
			continue
		}
		values = append(values, float64(m.value(c)))
		v.Boxes = append(v.Boxes, box{Check: c, Value: m.format(m.value(c))})
	}
	for i, r := range layout(values, diagramWidth, diagramHeight) {
		v.Boxes[i].Rect = percent(r)
		v.Boxes[i].Labeled = v.Boxes[i].Width >= 6 && v.Boxes[i].Height >= 6
	}
	return v
}

// percent converts a layout rect to percent of the diagram.
func percent(r Rect) Rect {
	return Rect{
		Left:   r.Left * 100 / diagramWidth,
		Top:    r.Top * 100 / diagramHeight,
		Width:  r.Width * 100 / diagramWidth,
		Height: r.Height * 100 / diagramHeight,
	}
}

func formatMs(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}
	return fmt.Sprintf("%.1f s", float64(ms)/1000)
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func formatErrors(n int64) string {
	if n == 1 {
		return "1 error line"
	}
	return fmt.Sprintf("%d error lines", n)
}

// Result names a check's outcome in words, so color never carries it alone.
func (c Check) Result() string {
	switch {
	case c.TimedOut:
		return "timed out"
	case c.Ok:
		return "passed"
	}
	return "failed"
}
