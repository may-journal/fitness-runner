package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// rollupFile sums many repos' scores per check and names no repo, PR or
// commit. It refuses score files of another version or of more than one fitness build.
type rollupFile struct {
	Version int `json:"version"`
	// Fitness is the build every score file scored.
	Fitness string `json:"fitness"`
	// Sets counts the score files summed.
	Sets int `json:"sets"`
	// Bugs, Caught, TestsCaught and NotScored sum the files' own.
	Bugs        int `json:"bugs"`
	Caught      int `json:"caught"`
	TestsCaught int `json:"testsCaught"`
	NotScored   int `json:"notScored"`
	// Checks holds one entry per check in any file, most caught first, then by name.
	Checks []checkRollup `json:"checks"`
}

// checkRollup is one check's score summed over the sets.
type checkRollup struct {
	Check string `json:"check"`
	// Sets counts the files that ran the check; Caught and Failed sum theirs.
	Sets   int `json:"sets"`
	Caught int `json:"caught"`
	Failed int `json:"failed"`
}

// rollup sums the score files its arguments name and prints the result as
// JSON.
func rollup(o options) error {
	total, err := sumScores(o.args)
	if err != nil {
		return err
	}
	out, err := json.MarshalIndent(total, "", "  ")
	fmt.Println(string(out))
	return err
}

// sumScores sums the score files at paths.
func sumScores(paths []string) (rollupFile, error) {
	total := rollupFile{Version: scoreVersion}
	if len(paths) == 0 {
		return total, fmt.Errorf("name the score files to roll up")
	}
	checks := map[string]*checkRollup{}
	for _, path := range paths {
		if err := total.add(path, paths[0], checks); err != nil {
			return total, err
		}
	}
	total.Checks = mostCaught(checks, func(c checkRollup) (int, string) { return c.Caught, c.Check })
	return total, nil
}

// add sums one score file into the totals and each check. Every file must
// score the same fitness build as first, in this format's version.
func (r *rollupFile) add(path, first string, checks map[string]*checkRollup) error {
	s, err := readScore(path)
	if err != nil {
		return err
	}
	if err := r.sameBuild(s, path, first); err != nil {
		return err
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

// readScore reads a score file in this format's version.
func readScore(path string) (scoreFile, error) {
	var s scoreFile
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("%s: %w", path, err)
	}
	if s.Version != scoreVersion {
		return s, fmt.Errorf("%s is score version %d, but rollup reads version %d", path, s.Version, scoreVersion)
	}
	return s, nil
}

// sameBuild takes the first file's fitness build, and refuses a file that
// scores another.
func (r *rollupFile) sameBuild(s scoreFile, path, first string) error {
	if r.Sets == 0 {
		r.Fitness = s.Fitness
	}
	if s.Fitness != r.Fitness {
		return fmt.Errorf("%s scores fitness %s, but %s scores %s; roll up one build at a time", path, s.Fitness, first, r.Fitness)
	}
	return nil
}
