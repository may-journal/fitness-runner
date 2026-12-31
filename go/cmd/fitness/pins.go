package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/internal/report"
)

// currentMajor is the major the checks and their bundle release on today.
// An unset checkVersions pins the bundle to it, or to an older major while the
// checks repo has released none of it.
const currentMajor = 2

// runCheckVersions prints each check the repo installs with its pin, one
// `<name> <pin>` line each in name order, for the installer to resolve.
func runCheckVersions(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "fitness check-versions: takes no arguments")
		return 2
	}
	pins, err := checkVersions(".")
	if err != nil {
		report.Error("fitness check-versions", err)
		return 1
	}
	for _, name := range slices.Sorted(maps.Keys(pins)) {
		fmt.Println(name, pins[name])
	}
	return 0
}

// checkVersions is root's checkVersions with a "*" pin spread over every
// released check, or every released check at its default when unset or empty.
func checkVersions(root string) (map[string]string, error) {
	cfg, err := loadConfig(root)
	if err != nil {
		return nil, err
	}
	if cfg == nil || len(cfg.CheckVersions) == 0 {
		return defaultPins()
	}
	if err := wrongPin(cfg.CheckVersions); err != nil {
		return nil, err
	}
	return withEveryCheck(cfg.CheckVersions)
}

// wrongPin says what is wrong with pins: a malformed one, else one of a
// check alone. It reads the release index only for well-formed pins.
func wrongPin(pins map[string]string) error {
	if err := badPin(pins); err != nil {
		return err
	}
	return loosePin(pins)
}

// loosePin fails the first pin of one check alone, in name order, once the
// release index lists a bundle. The bundle holds every check under "*".
func loosePin(pins map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(pins)) {
		if name != everyCheck && listsBundle() {
			return fmt.Errorf("checkVersions pins %s alone, but every check downloads in one bundle; pin the bundle with \"%s\", such as {\"%s\": \"v%d\"}", name, everyCheck, everyCheck, currentMajor)
		}
	}
	return nil
}

// listsBundle reports whether the fitness-checks release index lists a
// bundle of the checks.
func listsBundle() bool {
	installer, err := distribution.New("", "", os.Stderr)
	return err == nil && installer.ListsBundle(context.Background())
}

// everyCheck is the checkVersions name that pins every released check.
const everyCheck = "*"

// withEveryCheck gives every released check the "*" pin, when pins has one.
// A check pinned by its own name keeps its own pin.
func withEveryCheck(pins map[string]string) (map[string]string, error) {
	every, ok := pins[everyCheck]
	if !ok {
		return pins, nil
	}
	released, err := defaultPins()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for name := range released {
		out[name] = every
	}
	for name, pin := range pins {
		out[name] = pin
	}
	delete(out, everyCheck)
	return out, nil
}

// defaultPins pins every released check to the default major, but the ones the
// engine runs itself. The engine holds no check list, so the fitness-checks
// release index names them.
func defaultPins() (map[string]string, error) {
	installer, err := distribution.New("", "", os.Stderr)
	if err != nil {
		return nil, err
	}
	released, err := installer.ReleasedChecks(context.Background())
	if err != nil {
		return nil, err
	}
	pin, pins := installer.DefaultPin(context.Background(), currentMajor), map[string]string{}
	for _, name := range released {
		if name != localBranch {
			pins[name] = pin
		}
	}
	return pins, nil
}

// checkName matches a check's name, lowercase words joined by dashes.
var checkName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// pinPattern matches a pin: a major such as v1, or a release such as v1.2.3.
var pinPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))?$`)

// badPin fails the first pin, in name order, that is malformed or names a
// check the engine runs itself. A name with no release fails at install.
func badPin(pins map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(pins)) {
		if err := pinError(name, pins[name]); err != nil {
			return err
		}
	}
	return nil
}

// pinError says what is wrong with one pin, or nil.
func pinError(name, pin string) error {
	switch {
	case name != everyCheck && !checkName.MatchString(name):
		return fmt.Errorf("checkVersions names %q, which is no check name; `fitness list` names them", name)
	case name == localBranch:
		return fmt.Errorf("checkVersions pins %s, which runs inside the engine, so remove it", name)
	case !pinPattern.MatchString(pin):
		return fmt.Errorf("checkVersions pins %s to %q; use a major such as v1 or a release such as v1.2.3", name, pin)
	}
	return nil
}
