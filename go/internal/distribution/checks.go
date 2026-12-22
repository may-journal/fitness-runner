package distribution

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// checksRoot is where the checks repo publishes its releases: the bundle
// of every check, and the release index that lists it. FITNESS_CHECKS_REPO
// names that repo.
func checksRoot() string {
	return "https://github.com/" + conf.ChecksRepo() + "/releases"
}

// checkPrefix starts every check program's name and every check release tag.
const checkPrefix = "fitness-check-"

// maxCheckBytes bounds one archive and each program inside it.
const maxCheckBytes = 128 << 20

// CheckPin is one check a repo installs and its pin: a major such as v1, or
// an exact release such as v1.2.3.
type CheckPin struct {
	Name, Pin string
}

// ParsePins reads the `<name> <pin>` lines `fitness check-versions` prints.
func ParsePins(text string) ([]CheckPin, error) {
	var pins []CheckPin
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' }) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("fitness check-versions printed %q, not `<name> <pin>`", line)
		}
		pins = append(pins, CheckPin{Name: fields[0], Pin: fields[1]})
	}
	return pins, nil
}

// InstallChecks installs the bundle the pins share and returns a folder
// that links exactly those checks, for FITNESS_CHECKS_DIR. A pin no bundle
// holds fails, since no check downloads on its own.
func (i *Installer) InstallChecks(ctx context.Context, pins []CheckPin) (string, error) {
	if i.offline() {
		return "", errors.New("GitHub did not answer the release lookup, so no check installs")
	}
	ctx, cancel := context.WithTimeout(ctx, installTotal)
	defer cancel()
	i.quiet = true
	defer func() { i.quiet = false }()
	return i.installChecksBundle(ctx, pins)
}

// installTotal bounds a whole check install, so a slow network cannot hold a
// hook for long.
const installTotal = 5 * time.Minute

// firstField is the first word of text, or "" when it has none.
func firstField(text string) string {
	if fields := strings.Fields(text); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

// publishSet renames a staged set into place, keeping one another install
// published first.
func publishSet(staged, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	if err := os.Rename(staged, dir); err != nil && !exists(dir) {
		return err
	}
	return nil
}

// exists reports whether path exists.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
