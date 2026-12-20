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
}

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
