// Package bundled holds what the fixture checks share. Each check notes the
// process it ran in, so a test counts a run's processes.
package bundled

import (
	"fmt"
	"os"
)

// NotePID appends this process's id to the file BUNDLE_PIDS names, if any.
func NotePID() {
	path := os.Getenv("BUNDLE_PIDS")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, os.Getpid())
}
