package walkfs

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// TrackedFilesEnv names the variable handing every check the file ShareTracked
// wrote, so a run lists tracked files once.
const TrackedFilesEnv = "FITNESS_TRACKED_FILES"

// trackedMemo holds each root's tracked-file list for the process, so a walk
// never waits on git for another root and asks git once.
var trackedMemo = struct {
	sync.Mutex
	roots map[string]*trackedEntry
}{roots: map[string]*trackedEntry{}}

// trackedEntry is one root's list, filled once.
type trackedEntry struct {
	once sync.Once
	list trackedList
}

// trackedList is one root's tracked paths; ok is false outside git, and onDisk
// marks a list needing no stat.
type trackedList struct {
	files  []string
	ok     bool
	onDisk bool
}

// trackedFiles returns root's slash-separated tracked paths, preferring the
// runner's shared list; ok is false outside a git work tree.
func trackedFiles(root string) trackedList {
	key := filepath.Clean(root)
	trackedMemo.Lock()
	entry := trackedMemo.roots[key]
	if entry == nil {
		entry = &trackedEntry{}
		trackedMemo.roots[key] = entry
	}
	trackedMemo.Unlock()
	entry.once.Do(func() {
		var shared bool
		if entry.list, shared = sharedTracked(key); !shared {
			entry.list, _ = listTracked(key)
		}
	})
	return entry.list
}

// listTracked asks git for root's tracked paths, returning git's error when
// it cannot list them.
func listTracked(root string) (trackedList, error) {
	files, err := gitx.Repo(root).TrackedFiles()
	if err != nil {
		return trackedList{}, err
	}
	return trackedList{files: files, ok: true}, nil
}

// Shared is one run's tracked-file list. Env hands it to checks, Files counts
// its paths, Paths lists them for the runner, and Remove deletes it.
type Shared struct {
	Env   []string
	Files int
	Paths []string
	// Blobs maps each listed path git compares with the work tree to the
	// object ID and mode the index holds for it.
	Blobs map[string]IndexBlob
	// Index is the index file, and Stamp its stamp before the listing.
	Index, Stamp string
	Remove       func()
}

// IndexBlob is the content and mode the index holds for one path.
type IndexBlob struct{ ID, Mode string }

// ShareTracked writes root's tracked regular files to a temporary file so no
// check stats them again; on failure checks list their own.
func ShareTracked(root string) (Shared, error) {
	return PrepareTracked(root)()
}

// PrepareTracked starts listing root's tracked files now and returns the
// func that shares the list, to call once. Only that call writes the file,
// so a run that never asks leaves none behind.
func PrepareTracked(root string) func() (Shared, error) {
	type listed struct {
		snapshot
		err error
	}
	ready := make(chan listed, 1)
	go func() {
		s, err := trackedSnapshot(filepath.Clean(root))
		ready <- listed{s, err}
	}()
	return func() (Shared, error) {
		s := <-ready
		return shareSnapshot(s.snapshot, s.err)
	}
}

// snapshot is one listing of a root's tracked files: the shared file's
// content, its paths, their index blobs, and the index's stamp.
type snapshot struct {
	content      []byte
	paths        []string
	blobs        map[string]IndexBlob
	index, stamp string
}

// shareSnapshot writes a listed snapshot to the temporary file checks read.
func shareSnapshot(s snapshot, err error) (Shared, error) {
	none := Shared{Remove: func() {}}
	content, paths := s.content, s.paths
	if content == nil {
		return none, err
	}
	file, err := WriteShared("fitness-tracked-*", content)
	if err != nil {
		return none, nil
	}
	remove := func() { _ = os.Remove(file) }
	return Shared{Env: []string{TrackedFilesEnv + "=" + file}, Files: len(paths), Paths: paths, Blobs: s.blobs,
		Index: s.index, Stamp: s.stamp, Remove: remove}, nil
}

// WriteShared writes content to a new temporary file named by pattern and
// returns its path. A file it could not finish is removed.
func WriteShared(pattern string, content []byte) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// Remember hands this process the list s shares for root, so work the
// runner does itself lists no tracked files again. An empty s changes nothing.
func (s Shared) Remember(root string) {
	if s.Env == nil {
		return
	}
	entry := &trackedEntry{list: trackedList{files: s.Paths, ok: true, onDisk: true}}
	entry.once.Do(func() {})
	trackedMemo.Lock()
	defer trackedMemo.Unlock()
	trackedMemo.roots[filepath.Clean(root)] = entry
}

// trackedSnapshot lists root's tracked files, with no content when git or
// the index cannot be read.
func trackedSnapshot(root string) (snapshot, error) {
	index, err := gitx.Repo(root).GitPath("index")
	if err != nil {
		return snapshot{}, stalledOnly(err)
	}
	// The stamp is read before the listing, so an index rewritten in
	// between only makes checks list their own files.
	stamp, ok := indexStamp(index)
	entries, err := gitx.Repo(root).IndexEntries()
	if err != nil || !ok {
		return snapshot{}, stalledOnly(err)
	}
	paths, blobs := regularEntries(entries)
	files := onDisk(root, paths)
	return snapshot{content: encodeTracked([]string{root, index, stamp}, files), paths: files, blobs: blobs, index: index, stamp: stamp}, nil
}

// regularEntries keeps the paths whose index mode is a regular file, once
// each, with the blob each names. An unmerged path keeps only its first
// stage and no blob, as does an entry git does not compare with the disk.
func regularEntries(entries []gitx.IndexEntry) ([]string, map[string]IndexBlob) {
	paths := make([]string, 0, len(entries))
	blobs := make(map[string]IndexBlob, len(entries))
	for i, e := range entries {
		if i > 0 && entries[i-1].Path == e.Path {
			delete(blobs, e.Path)
		} else if regularMode(e.Mode) {
			paths = append(paths, e.Path)
			keepBlob(blobs, e)
		}
	}
	return paths, blobs
}

// keepBlob records e's blob and mode when git compares e with the disk.
func keepBlob(blobs map[string]IndexBlob, e gitx.IndexEntry) {
	if !e.Unwatched {
		blobs[e.Path] = IndexBlob{ID: e.Blob, Mode: e.Mode}
	}
}

// regularMode reports whether an index mode names a regular file.
func regularMode(mode string) bool {
	return mode == "100644" || mode == "100755"
}

// onDisk keeps the paths that are still regular files under root, stating
// them in parallel workers, one per CPU, in their input order.
func onDisk(root string, paths []string) []string {
	present := par.Map(len(paths), 0, func(i int) bool { return RegularFile(root, paths[i]) })
	kept := make([]string, 0, len(paths))
	for i, path := range paths {
		if present[i] {
			kept = append(kept, path)
		}
	}
	return kept
}

// stalledOnly keeps err only when git stalled at its deadline, since any other
// failure just means checks list their own files.
func stalledOnly(err error) error {
	if gitx.Stalled(err) {
		return err
	}
	return nil
}

// indexStamp names the index's version by inode, mtime and size, because git
// renames a new index into place.
func indexStamp(index string) (string, bool) {
	info, err := os.Stat(index)
	if err != nil {
		return "", false
	}
	var inode uint64
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		inode = st.Ino
	}
	return fmt.Sprintf("%d:%d:%d", inode, info.ModTime().UnixNano(), info.Size()), true
}

// encodeTracked is the shared file's content: the header entries (root,
// index path, index stamp), then each tracked path, every entry
// NUL-terminated.
func encodeTracked(header, files []string) []byte {
	var b bytes.Buffer
	for _, entry := range append(header, files...) {
		b.WriteString(entry)
		b.WriteByte(0)
	}
	return b.Bytes()
}

// sharedTracked reads the runner's list when it names root and the index is
// unchanged, ignoring any other.
func sharedTracked(root string) (trackedList, bool) {
	path := os.Getenv(TrackedFilesEnv)
	if path == "" {
		return trackedList{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return trackedList{}, false
	}
	return parseShared(root, data)
}

// parseShared decodes the shared file's content, accepting it only when it
// lists root and its index stamp is still current.
func parseShared(root string, data []byte) (trackedList, bool) {
	entries := bytes.SplitN(data, []byte{0}, 4)
	if len(entries) < 4 || string(entries[0]) != root {
		return trackedList{}, false
	}
	if stamp, ok := indexStamp(string(entries[1])); !ok || stamp != string(entries[2]) {
		return trackedList{}, false
	}
	return trackedList{files: splitNUL(entries[3]), ok: true, onDisk: true}, true
}

// splitNUL splits git's NUL-terminated `-z` output into its entries,
// dropping empty ones.
func splitNUL(out []byte) []string {
	var entries []string
	for _, entry := range bytes.Split(out, []byte{0}) {
		if len(entry) > 0 {
			entries = append(entries, string(entry))
		}
	}
	return entries
}
