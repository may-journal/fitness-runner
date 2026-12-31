package distribution

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// hookBundle matches the engine bundle a settings file's Fitness hook runs,
// capturing its folder in the cache.
var hookBundle = regexp.MustCompile(`(fitness-[0-9.]+-[^/\\]+-[0-9a-f]{64})/bundle-[^/]+/fitness['"\\]* ` + claudeHookArg)

// MoveClaudeHooks points each recorded Claude Code settings file at the
// release that holds program, when its hooks run an older one. A release
// asked for by its exact version stays.
func MoveClaudeHooks(program string, log io.Writer) {
	bin := filepath.Dir(program)
	key, ok := bundleOf(bin)
	if !ok {
		return
	}
	cache := filepath.Dir(key)
	_, version, _ := engineVersion(key)
	stale := slices.DeleteFunc(readPointers(cache), func(file string) bool { return !runsOlder(file, cache, version) })
	if len(stale) == 0 {
		return
	}
	if err := WriteClaudeSettings(bin, stale, log); err != nil {
		fmt.Fprintf(log, "fitness: warning: the Claude hooks stay on an older release: %v\n", err)
	}
}

// runsOlder reports whether a settings file's Fitness hooks run a release
// before version that nobody asked for by its exact version.
func runsOlder(file, cache, version string) bool {
	info, err := os.Stat(file)
	if err != nil || info.IsDir() {
		return false
	}
	data, _ := os.ReadFile(file)
	m := hookBundle.FindSubmatch(data)
	if m == nil {
		return false
	}
	key := filepath.Join(cache, string(m[1]))
	_, runs, _ := engineVersion(key)
	return newer(version, runs) && !exists(filepath.Join(key, requestedMarker))
}
