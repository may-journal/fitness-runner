package aftereffect

import (
	"fmt"
	"time"
)

// LastRun is one run judging a target, which every verdict states so nobody
// needs the run log.
type LastRun struct {
	At time.Time
	// Trigger names what started the run in words, such as "description
	// edited".
	Trigger string
	// Checks counts the checks that ran on the target and judged it.
	Checks int
	// Sweep marks a run over many targets, which leaves an unchanged
	// verdict as it is to spare the API limit.
	Sweep bool
}

// refreshes reports whether the run rewrites a verdict that says the same.
func (r *LastRun) refreshes() bool { return r != nil && !r.Sweep }

// Line is the last-run line a verdict and a run summary show, or "" for no
// run.
func (r *LastRun) Line() string {
	if r == nil {
		return ""
	}
	noun := "checks"
	if r.Checks == 1 {
		noun = "check"
	}
	return fmt.Sprintf("Last run %s · %s · %d %s judged it", r.At.UTC().Format("2006-01-02 15:04 UTC"), r.Trigger, r.Checks, noun)
}
