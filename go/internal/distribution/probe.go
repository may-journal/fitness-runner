package distribution

import (
	"crypto/sha256"
	"fmt"
)

// silentProbeName is the cache file recording that a probe of host through
// proxy got no answer. Another proxy probes anew.
func silentProbeName(host, proxy string) string {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(host+" "+proxy)))
	return "probe-silent-" + key[:16] + ".json"
}

// SilentProbeRecorded reports whether a commit hook's probe of host through
// proxy timed out within unansweredFresh. Only commit hooks read it, so a
// commit's second hook waits for none while other runs probe afresh.
func SilentProbeRecorded(host, proxy string) bool {
	if !atCommit() {
		return false
	}
	cache, err := CacheDir()
	if err != nil {
		return false
	}
	_, ok := readFresh[string](cache, silentProbeName(host, proxy), unansweredFresh)
	return ok
}

// RecordSilentProbe records, from a commit hook only, that a probe of host
// through proxy timed out. A failed write means the next hook probes again.
func RecordSilentProbe(host, proxy string) {
	if !atCommit() {
		return
	}
	if cache, err := CacheDir(); err == nil {
		recordFresh(cache, silentProbeName(host, proxy), host)
	}
}
