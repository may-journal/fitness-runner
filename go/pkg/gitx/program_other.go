//go:build !darwin

package gitx

// program returns the git every call starts: the one PATH finds.
func program() string {
	return "git"
}
