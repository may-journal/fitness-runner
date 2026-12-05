package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// shim is the macOS launcher, which finds the developer tools' git again
// on every call.
const shim = "/usr/bin/git"

// selectLink points at the developer directory `xcode-select` chose.
const selectLink = "/var/db/xcode_select_link"

// commandLineTools is the developer directory of an install without Xcode.
const commandLineTools = "/Library/Developer/CommandLineTools"

// program returns the git every call starts. When PATH finds only the
// shim, that is the git the shim would start, found once.
var program = sync.OnceValue(func() string {
	if found, err := exec.LookPath("git"); err != nil || found != shim {
		return "git"
	}
	selected, _ := os.Readlink(selectLink)
	for _, dir := range []string{os.Getenv("DEVELOPER_DIR"), selected, commandLineTools} {
		if git := filepath.Join(dir, "usr", "bin", "git"); runs(dir, git) {
			return git
		}
	}
	return "git"
})

// runs reports whether git is a file in a named dir that the user may
// execute.
func runs(dir, git string) bool {
	info, err := os.Stat(git)
	return dir != "" && err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
}
