package main

import (
	"errors"
	"fmt"
	"slices"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// knownProfiles are the profiles a config may pick.
var knownProfiles = []string{checkkit.ProfileUniversal, checkkit.ProfileLocal}

// runProfiles is the profiles key of root's config, nil to run every
// profile. A config that fails to load runs every profile, since setup
// already reports it.
func runProfiles(root string) []string {
	cfg, _ := conf.Load(root)
	return profilesOf(cfg)
}

// profilesOf is cfg's profiles key, nil for a nil config.
func profilesOf(cfg *conf.Config) []string {
	if cfg == nil {
		return nil
	}
	return cfg.Profiles
}

// runsOff reports whether cfg turns check name off, or its profiles leave
// it out, so a hook or GitHub command skips it.
func runsOff(cfg *conf.Config, name string) bool {
	return turnedOff(cfg, name) || profiledOut(name, profilesOf(cfg))
}

// outsideProfiles says why profiles leave out a check that declares desc,
// or "" when they run it. Empty profiles run every check.
func outsideProfiles(desc checkkit.Describe, profiles []string) string {
	profile := checkkit.ProfileOf(desc)
	if len(profiles) == 0 || slices.Contains(profiles, profile) {
		return ""
	}
	return "its profile, " + profile + ", is not in profiles"
}

// byProfile keeps the checks profiles run and groups the rest as skipped.
// A check whose handshake failed stays in, so its row says why.
func byProfile(checks []resolved, profiles []string) (kept []resolved, skipped skipGroups) {
	for _, c := range checks {
		if why := outsideProfiles(c.desc, profiles); why != "" && c.describeErr == "" {
			skipped.add(why, c.name)
			continue
		}
		kept = append(kept, c)
	}
	return kept, skipped
}

// profiledSuite is suite without the checks among checks that profiles
// leave out.
func profiledSuite(suite []string, checks []resolved, profiles []string) []string {
	_, outside := byProfile(checks, profiles)
	why := outside.reasons()
	return slices.DeleteFunc(slices.Clone(suite), func(name string) bool { return why[name] != "" })
}

// insideProfiles is names without the checks profiles leave out. It asks the
// checks side by side, so several slow ones wait together.
func insideProfiles(names, profiles []string) []string {
	out := par.Map(len(names), len(names), func(i int) bool { return profiledOut(names[i], profiles) })
	kept := make([]string, 0, len(names))
	for i, name := range names {
		if !out[i] {
			kept = append(kept, name)
		}
	}
	return kept
}

// profileWhy says why profiles leave out check name, or "" when they run
// it. A check with no program, or a failed handshake, stays in, so its
// lookup reports why it cannot run.
func profileWhy(name string, profiles []string) string {
	if len(profiles) == 0 {
		return ""
	}
	program, err := programOf(name)
	if err != nil {
		return ""
	}
	desc, note := describe(program)
	if note != "" {
		return ""
	}
	return outsideProfiles(desc, profiles)
}

// profiledOut reports whether profiles leave out check name.
func profiledOut(name string, profiles []string) bool {
	return profileWhy(name, profiles) != ""
}

// listedProfile is the profile `fitness list` prints for c, or "" when its
// handshake failed, since it declared none.
func listedProfile(c resolved) string {
	if c.describeErr != "" {
		return ""
	}
	return checkkit.ProfileOf(c.desc)
}

// profileErrors is an error for each profile the config names that is no
// profile, and for each required check the profiles leave out.
func profileErrors(checks []resolved, profiles []string) error {
	return errors.Join(unknownProfiles(profiles), requiredOutsideProfiles(checks, profiles))
}

// unknownProfiles is an error for each name in profiles that is no profile,
// as a typo that would skip every check.
func unknownProfiles(profiles []string) error {
	var errs []error
	for _, name := range profiles {
		if !slices.Contains(knownProfiles, name) {
			errs = append(errs, fmt.Errorf("profiles names %s, which is no profile; use %s or %s", name, checkkit.ProfileUniversal, checkkit.ProfileLocal))
		}
	}
	return errors.Join(errs...)
}

// requiredOutsideProfiles is an error for each required check the profiles
// leave out, since the run could never prove it ran.
func requiredOutsideProfiles(checks []resolved, profiles []string) error {
	var errs []error
	for _, c := range checks {
		if c.required && outsideProfiles(c.desc, profiles) != "" {
			errs = append(errs, fmt.Errorf("requiredChecks names %s, whose profile, %s, is not in profiles; add the profile or drop the check", c.name, checkkit.ProfileOf(c.desc)))
		}
	}
	return errors.Join(errs...)
}
