package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// rollupFile sums many repos' scores per check and names no repo, PR or
// commit. go/docs/bug-set.md has its fields.
type rollupFile struct {
	Version     int           `json:"version"`
	Sets        int           `json:"sets"`
	Bugs        int           `json:"bugs"`
	Caught      int           `json:"caught"`
	TestsCaught int           `json:"testsCaught"`
	NotScored   int           `json:"notScored"`
	Checks      []checkRollup `json:"checks"`
}

// checkRollup is one check's score summed over the sets.
type checkRollup struct {
	Check  string `json:"check"`
	Sets   int    `json:"sets"`
	Caught int    `json:"caught"`
	Failed int    `json:"failed"`
}

// rollup sums the score files its arguments name and prints the result as
// JSON.
func rollup(o options) error {
	if len(o.args) == 0 {
		return fmt.Errorf("name the score files to roll up")
	}
	total := rollupFile{Version: scoreVersion}
	checks := map[string]*checkRollup{}
	for _, path := range o.args {
		if err := total.add(path, checks); err != nil {
			return err
		}
	}
	total.Checks = mostCaught(checks, func(c checkRollup) (int, string) { return c.Caught, c.Check })
	out, err := json.MarshalIndent(total, "", "  ")
	fmt.Println(string(out))
	return err
}

// add sums one score file into the totals and each check.
func (r *rollupFile) add(path string, checks map[string]*checkRollup) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var s scoreFile
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	r.Sets++
	r.Bugs, r.Caught, r.TestsCaught, r.NotScored = r.Bugs+s.Bugs, r.Caught+s.Caught, r.TestsCaught+s.TestsCaught, r.NotScored+s.NotScored
	for _, c := range s.Checks {
		if checks[c.Check] == nil {
			checks[c.Check] = &checkRollup{Check: c.Check}
		}
		sum := checks[c.Check]
		sum.Sets, sum.Caught, sum.Failed = sum.Sets+1, sum.Caught+c.Caught, sum.Failed+c.Failed
	}
	return nil
}
