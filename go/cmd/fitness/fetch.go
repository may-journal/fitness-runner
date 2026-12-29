package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// checksCommands are the subcommands that run, describe or judge GitHub
// bodies with checks, so they fetch the missing ones. A run, a flag or a
// check name fetches too.
var checksCommands = []string{
	"check", "hook", "list", "explain", "config", "branch-check", "pr-check", "dependabot-pr",
	"issue-check", "plan-check", "close-check", "dupe-check", "comment-check", "share",
}

// fetchMissingChecks installs the checks the repo pins, or every released
// check at v1 when it pins none, once any of them is missing. The engine holds
// no checks, so a plain `fitness` after `go install` judges as an install does.
func fetchMissingChecks(args []string) {
	if !needsChecks(args) {
		return
	}
	pins, err := checkVersions(".")
	if err != nil {
		pinsError = err
		fmt.Fprintf(os.Stderr, "fitness: warning: could not read the checks the repo pins: %v; install them with `fitness-install --with-checks`\n", err)
		return
	}
	if missing := hookPins(args, missingPins(pins)); len(missing) > 0 {
		installMissing(missing, len(args) > 0 && args[0] == "hook")
	}
}

// pinsError is why the checks the repo pins could not be read or installed,
// or nil. A check then missing names it as why it could not run.
var pinsError error

// installMissing installs every missing pin and hands the checks to the run.
// hook says a `fitness hook` command line asked for them.
func installMissing(missing map[string]string, hook bool) {
	dir, err := installPins(missing, false)
	if err != nil {
		pinsError = err
		fmt.Fprintf(os.Stderr, "fitness: warning: could not install the checks the repo pins: %v; install them with `fitness-install --with-checks`\n", err)
		noteFailedFetches(missing, err)
		if failsRun(err, hook) {
			fetchFatal = err
		}
		return
	}
	addFetched(dir)
}

// fetchFatal is why the pinned checks that failed to install fail the run.
// It is nil when their info rows let the run go on.
var fetchFatal error

// failsRun reports whether err, from installing the pinned checks, fails the
// run. A bundle failing its SHA-256 does anywhere, any other failure in CI outside a hook.
func failsRun(err error, hook bool) bool {
	return errors.Is(err, distribution.ErrChecksum) || (inCI() && !hook && os.Getenv("FITNESS_INTERNAL_HOOK") == "")
}

// fetchFailures holds, by name, the note of each pinned check the run could
// not install. Its row says why, as info, or failed when fetchFatal is set.
var fetchFailures = map[string]string{}

// noteFailedFetches notes why each missing pin was not installed.
func noteFailedFetches(missing map[string]string, why error) {
	for name := range missing {
		fetchFailures[name] = fmt.Sprintf("check %s could not be fetched, so it judged nothing: %v", name, why)
	}
}

// failedFetch is the info note of check name when the run could not
// fetch it. A local check of that name builds instead, so it has none.
func failedFetch(name string) (string, bool) {
	note, ok := fetchFailures[name]
	if _, local := localBins[name]; local {
		return "", false
	}
	return note, ok
}

// withoutFailedFetches keeps each check that could not be fetched out of
// the run. It returns the rest, and the info note of each one kept out.
func withoutFailedFetches(checks []resolved) ([]resolved, map[string]string) {
	notes := map[string]string{}
	var kept []resolved
	for _, c := range checks {
		if note, ok := failedFetch(c.name); ok {
			notes[c.name] = note
			continue
		}
		kept = append(kept, c)
	}
	return kept, notes
}

// addFetched adds each program in dir that no installed program provides,
// and hands dir to the checks this run starts, such as local-branch.
func addFetched(dir string) {
	_ = os.Setenv(checkkit.ChecksDirEnv, dir)
	if installedPrograms == nil {
		installedPrograms = map[string]string{}
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		name, ok := strings.CutPrefix(entry.Name(), checkkit.BinPrefix)
		if ok && installedPrograms[name] == "" {
			installedPrograms[name] = filepath.Join(dir, entry.Name())
		}
	}
}

// needsChecks reports whether a run with args runs checks and has none handed
// to it, as fitness-install hands them through FITNESS_CHECKS_DIR.
func needsChecks(args []string) bool {
	// --no-builtins tests a clean install, so it judges only what is installed.
	if os.Getenv(checkkit.ChecksDirEnv) != "" || builtinsOff() || listsBuiltins(args) {
		return false
	}
	return len(args) == 0 || runsChecks(args[0])
}

// listsBuiltins reports whether args are `check --list`, which names only
// the checks the engine runs itself. An install runs it on every new
// bundle, so it fetches nothing.
func listsBuiltins(args []string) bool {
	return len(args) > 1 && args[0] == "check" && args[1] == "--list"
}

// runsChecks reports whether a command line starting with first runs or
// describes checks: a flag, a check name or one of checksCommands.
func runsChecks(first string) bool {
	_, subcommand := subcommands[first]
	return strings.HasPrefix(first, "-") || !subcommand || slices.Contains(checksCommands, first)
}

// missingPins keeps the pins whose check is not installed.
func missingPins(pins map[string]string) map[string]string {
	missing := map[string]string{}
	for name, pin := range pins {
		if installedPrograms[name] == "" {
			missing[name] = pin
		}
	}
	return missing
}

// installPins installs the pinned checks bundle, verified by checksum, into
// the user's cache, and returns the folder that links them. fills downloads
// it even when a lookup got no answer, for a command that fills the cache.
func installPins(pins map[string]string, fills bool) (string, error) {
	installer, err := distribution.New("", "", os.Stderr)
	if err != nil {
		return "", err
	}
	installer.Fills = installer.Fills || fills
	return installer.InstallChecks(context.Background(), pinList(pins))
}

// hookPins narrows missing to the checks a commit-msg hook runs, which
// judge the message alone; any other command line keeps them all.
func hookPins(argv []string, missing map[string]string) map[string]string {
	if len(argv) < 2 || !slices.Equal(argv[:2], []string{"hook", "commit-msg"}) {
		return missing
	}
	kept := map[string]string{}
	for _, name := range commitMsgChecks() {
		if pin, ok := missing[name]; ok {
			kept[name] = pin
		}
	}
	return kept
}
