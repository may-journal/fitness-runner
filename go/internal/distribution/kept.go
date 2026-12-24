package distribution

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// downloadsDirEnv names the folder a self-hosted runner keeps downloads in
// between jobs, which the root action sets there. Unset, nothing is kept.
const downloadsDirEnv = "FITNESS_DOWNLOADS_DIR"

// keptFor is how long a kept download goes unused before a new one deletes it.
const keptFor = 7 * 24 * time.Hour

// verified returns asset's bytes, whose SHA-256 must be digest, from the
// copy an earlier job kept or else from get. Other jobs may write to that
// folder, so digest must come from elsewhere.
func (i *Installer) verified(digest, asset string, get func() ([]byte, error)) ([]byte, error) {
	if data, ok := i.kept(digest, asset); ok {
		return data, nil
	}
	data, err := get()
	if err := matching(data, err, digest, asset); err != nil {
		return nil, err
	}
	i.keep(digest, data)
	return data, nil
}

// kept reads the download with SHA-256 digest from the runner's folder, and
// reports whether it is there whole. Callers use these bytes and never the
// file, so a job changing it later changes nothing they run.
func (i *Installer) kept(digest, asset string) ([]byte, bool) {
	path := keptPath(digest)
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	data, ok := cachedArchive(path, digest)
	if !ok {
		fmt.Fprintf(i.Log, "fitness: warning: the kept %s does not match its SHA-256, so it downloads again\n", asset)
		return nil, false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return data, true
}

// keep stores data under its SHA-256 digest through a renamed temporary file,
// then deletes what no job used for keptFor. A failure only means the next
// job downloads again.
func (i *Installer) keep(digest string, data []byte) {
	path := keptPath(digest)
	if path == "" {
		return
	}
	err := os.MkdirAll(filepath.Dir(path), 0700)
	if err == nil {
		err = writeAtomic(path, data)
	}
	if err != nil {
		fmt.Fprintf(i.Log, "fitness: warning: the next job downloads again: %v\n", err)
	}
	pruneOlder(filepath.Dir(path), keptFor)
}

// keptPath is where the runner keeps the download with SHA-256 digest, or ""
// when it keeps none.
func keptPath(digest string) string {
	dir := os.Getenv(downloadsDirEnv)
	if dir == "" || !hashPattern.MatchString(digest) {
		return ""
	}
	return filepath.Join(dir, digest)
}

// KeepSelf keeps the running installer for the runner's next job, under the
// SHA-256 of its own bytes. The action takes it only by the hash GitHub lists.
func (i *Installer) KeepSelf() {
	exe, err := os.Executable()
	if err != nil || os.Getenv(downloadsDirEnv) == "" {
		return
	}
	data, err := readCacheFile(exe, maxArchiveBytes)
	if err != nil {
		return
	}
	digest := contentHash(data)
	if _, ok := i.kept(digest, "installer"); !ok {
		i.keep(digest, data)
	}
}
