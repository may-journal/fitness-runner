package metadata

import (
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// infoMark opens a judgment line that is info, which each report splits out
// with splitInfo so it never fails a run.
const infoMark = "\x00info\x00"

// readFailure is the line for a read that failed with err. It is info when
// err blames the environment, else a finding.
func readFailure(line string, err error) string {
	if checkkit.IsInternal(err) {
		return infoMark + line
	}
	return line
}

// splitInfo separates the info lines of a judgment from its findings.
func splitInfo(lines []string) (errs, info []string) {
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, infoMark); ok {
			info = append(info, rest)
		} else {
			errs = append(errs, line)
		}
	}
	return errs, info
}
