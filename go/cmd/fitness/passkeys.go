package main

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/comments"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/lang"
	"github.com/may-journal/fitness-runner/go/pkg/par"
	"github.com/may-journal/fitness-runner/go/pkg/walkfs"
)

// treeContent names the content of every file a run may judge: the tracked
// files, the scoped files and the staged files.
type treeContent struct {
	root    string
	tracked []string
	// ids maps each path to its content: the blob the index holds, or a
	// hash of a file git finds changed.
	ids map[string]string
	// whole hashes every tracked path with its content, and names every
	// tracked path alone.
	whole, names string
	scoped       []string
	isScoped     bool
	staged       []string
}

// config names the content of the repo's config file, tracked or not.
func (t treeContent) config() string {
	return t.ids[conf.FileName]
}

// inputKeys hashes the inputs of each reusable check, as the Reused passes
// section of docs/check-protocol.md lists them.
func inputKeys(root string, checks []resolved, passthrough, env []string, tracked walkfs.Shared, changed unstagedFiles) map[string]string {
	var able []resolved
	for _, c := range checks {
		if reusable(c) {
			able = append(able, c)
		}
	}
	if len(able) == 0 {
		return map[string]string{}
	}
	tree := readTree(root, tracked, env, changed)
	shared := sharedInputs(passthrough, env)
	reads := tree.readsOf(able)
	out := make(map[string]string, len(able))
	for _, c := range able {
		out[c.name] = keyOf(c, shared, reads[patternsKey(c.desc)])
	}
	return out
}

// readTree names the content of the tracked files and the run's own. It
// reads only the files git finds changed and those the index does not hold.
func readTree(root string, tracked walkfs.Shared, env []string, changed unstagedFiles) treeContent {
	t := treeContent{root: root, tracked: tracked.Paths, ids: map[string]string{}}
	t.scoped = scopedFiles(env)
	t.isScoped = t.scoped != nil
	t.staged = stagedFiles(env)
	paths := unstaged(tracked, slices.Concat(tracked.Paths, t.scoped, t.staged, []string{conf.FileName}), changed)
	hashed := par.Map(len(paths), 0, func(i int) string { return fileID(root, paths[i], tracked.Blobs) })
	for i, file := range paths {
		t.ids[file] = hashed[i]
	}
	whole, names := sha256.New(), sha256.New()
	for _, file := range tracked.Paths {
		if t.ids[file] == "" {
			t.ids[file] = blobID(tracked.Blobs[file])
		}
		writeField(whole, file, t.ids[file])
		writeField(names, file)
	}
	t.whole, t.names = hex.EncodeToString(whole.Sum(nil)), hex.EncodeToString(names.Sum(nil))
	return t
}

// stagedFiles lists the files env names as staged, or nil.
func stagedFiles(env []string) []string {
	var staged []string
	for _, entry := range env {
		if list, ok := strings.CutPrefix(entry, "FITNESS_STAGED_FILES="); ok {
			staged = lines(list)
		}
	}
	return staged
}

// unstagedFiles waits for the files `git diff-files` lists as changed.
type unstagedFiles func() ([]string, error)

// startUnstaged starts `git diff-files` in root when a check may reuse a
// pass, so git answers while the run picks its checks.
func startUnstaged(root string, checks []resolved, tracked walkfs.Shared) unstagedFiles {
	if _, err := distribution.CacheDir(); err != nil || !reusesPasses(tracked) || !slices.ContainsFunc(checks, reusable) {
		return gitx.Repo(root).Unstaged
	}
	done := make(chan struct{})
	var paths []string
	var err error
	go func() {
		defer close(done)
		paths, err = gitx.Repo(root).Unstaged()
	}()
	return func() ([]string, error) {
		<-done
		return paths, err
	}
}

// unstaged lists the files to read: those git finds changed, and each of
// judged with no blob in the index. Every tracked file is read when git
// fails, or when git met a newer index than the listing did.
func unstaged(tracked walkfs.Shared, judged []string, listed unstagedFiles) []string {
	changed, err := listed()
	if err != nil || tracked.IndexChanged() {
		changed = slices.Clone(tracked.Paths)
	}
	for _, file := range judged {
		if _, ok := tracked.Blobs[file]; !ok {
			changed = append(changed, file)
		}
	}
	slices.Sort(changed)
	return slices.Compact(changed)
}

// blobID names a file by the blob and mode the index holds for it, as
// fileID names it once read.
func blobID(b walkfs.IndexBlob) string {
	return b.ID + " " + b.Mode
}

// fileID names one file's content and mode as git would once it is staged.
// A file that cannot be read is missing.
func fileID(root, rel string, blobs map[string]walkfs.IndexBlob) string {
	file := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(file)
	data, readErr := os.ReadFile(file)
	if err != nil || readErr != nil {
		return missing
	}
	h := sha1.New()
	if len(blobs[rel].ID) == hex.EncodedLen(sha256.Size) {
		h = sha256.New()
	}
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return blobID(walkfs.IndexBlob{ID: hex.EncodeToString(h.Sum(nil)), Mode: gitMode(info.Mode())})
}

// missing names a file that cannot be read, such as one deleted from disk.
const missing = "missing"

// gitMode is the index mode git gives a regular file of mode.
func gitMode(mode os.FileMode) string {
	if mode&0o111 != 0 {
		return "100755"
	}
	return "100644"
}

// patternsKey names the patterns that decide which files d reads, so the
// checks that share them hash those files once.
func patternsKey(d checkkit.Describe) string {
	d = checkkit.Effective(d)
	return strings.Join([]string{fmt.Sprint(checkkit.Requiring(d, checkkit.RequiresRepo)), namesOnly(d), d.Files, d.Exclude, d.Needs}, "\x00")
}

// readsOf hashes, for each distinct patternsKey among checks, the content
// of the files such a check reads.
func (t treeContent) readsOf(checks []resolved) map[string]string {
	var kinds []checkkit.Describe
	seen := map[string]bool{}
	for _, c := range checks {
		if key := patternsKey(c.desc); !seen[key] {
			seen[key] = true
			kinds = append(kinds, c.desc)
		}
	}
	f := newFinds(slices.Concat(t.tracked, t.scoped, t.staged))
	hashes := par.Map(len(kinds), 0, func(i int) string { return t.readBy(kinds[i], f) })
	out := make(map[string]string, len(kinds))
	for i, d := range kinds {
		out[patternsKey(d)] = hashes[i]
	}
	return out
}

// readBy hashes what a check described by d reads, its files or their
// names alone. Those are every tracked file when it requires the repo, else
// those its patterns find.
func (t treeContent) readBy(d checkkit.Describe, f *finds) string {
	h := sha256.New()
	_, err := checkkit.PatternsOf(d)
	e := checkkit.Effective(d)
	names := namesOnly(d) != ""
	if err != nil || checkkit.Requiring(e, checkkit.RequiresRepo) {
		t.repoBy(h, names)
	} else {
		t.patternsBy(h, e, f, names)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// repoBy hashes into h every tracked file, or with names alone every
// tracked path, and the run's scoped and staged files.
func (t treeContent) repoBy(h hash.Hash, names bool) {
	if !names {
		writeField(h, "repo", fmt.Sprint(t.isScoped), t.whole, t.config())
		t.writeFiles(h, t.scoped)
		t.writeFiles(h, t.staged)
		return
	}
	writeField(h, "repo names", fmt.Sprint(t.isScoped), t.config())
	for _, list := range [][]string{t.tracked, t.scoped, t.staged} {
		t.writeNames(h, list)
	}
}

// patternsBy hashes into h the files e's patterns find, and the files every
// check reads. With names alone it hashes only the paths it finds.
func (t treeContent) patternsBy(h hash.Hash, e checkkit.Describe, f *finds, names bool) {
	files, exclude, needs := f.of(e.Files), f.of(e.Exclude), f.of(e.Needs)
	reads := func(file string) bool {
		i := f.at[file]
		return found(files, i, true) && !found(exclude, i, false) || found(needs, i, false) || readByAll(file)
	}
	if names {
		writeField(h, "names", fmt.Sprint(t.isScoped), t.config())
	} else {
		writeField(h, "files", fmt.Sprint(t.isScoped), t.names, t.config())
	}
	for _, list := range [][]string{t.tracked, t.scoped, t.staged} {
		read := slices.DeleteFunc(slices.Clone(list), func(file string) bool { return !reads(file) })
		if names {
			t.writeNames(h, read)
		} else {
			t.writeFiles(h, read)
		}
	}
}

// namesOnly is CacheNames when d reads only the paths its patterns find,
// else "".
func namesOnly(d checkkit.Describe) string {
	if d.Cache == checkkit.CacheNames {
		return d.Cache
	}
	return ""
}

// finds holds, for each pattern a run's checks share, which of its paths
// the pattern finds, so each pattern meets each path once.
type finds struct {
	paths []string
	at    map[string]int
	memo  sync.Map
}

// newFinds indexes paths for the patterns to come.
func newFinds(paths []string) *finds {
	f := &finds{paths: paths, at: make(map[string]int, len(paths))}
	for i, file := range paths {
		f.at[file] = i
	}
	return f
}

// of lists, by index, whether pattern finds each path, or nil for no
// pattern. The caller compiled pattern once already.
func (f *finds) of(pattern string) []bool {
	if pattern == "" {
		return nil
	}
	once, _ := f.memo.LoadOrStore(pattern, sync.OnceValue(func() []bool {
		re := regexp.MustCompile(pattern)
		out := make([]bool, len(f.paths))
		for i, file := range f.paths {
			out[i] = re.MatchString(file)
		}
		return out
	}))
	return once.(func() []bool)()
}

// found is whether the pattern behind matches finds path i, or empty when
// it has no pattern.
func found(matches []bool, i int, empty bool) bool {
	if matches == nil {
		return empty
	}
	return matches[i]
}

// readByAll reports a file every check reads whatever its patterns. Such a
// file is the config, or an attributes file, which marks generated files.
func readByAll(file string) bool {
	return file == conf.FileName || path.Base(file) == ".gitattributes"
}

// keyOf hashes c's inputs, given the hash of the files it reads. It returns
// "" for a program with no stamp, such as a script that declares no cache.
func keyOf(c resolved, shared, reads string) string {
	slot, stamped := slotFor(c.prog)
	desc, err := json.Marshal(c.desc)
	declared := slot.stamp.Path != "" && slices.Contains([]string{checkkit.CacheFiles, checkkit.CacheNames}, c.desc.Cache)
	if !stamped && !declared || err != nil {
		return ""
	}
	h := sha256.New()
	writeField(h, "pass 3", version, fmt.Sprint(checkkit.Protocol), c.name, c.prog.Path, c.prog.Name, string(desc), shared)
	writeField(h, fmt.Sprint(slot.stamp.Size, slot.stamp.Mod, slot.stamp.Inode), strings.Join(checkDirEnv(c.name), "\n"))
	writeField(h, reads)
	return hex.EncodeToString(h.Sum(nil))
}

// writeNames hashes each of paths and whether it is on disk, then where the
// list ends. A file every check reads keeps its content.
func (t treeContent) writeNames(h hash.Hash, paths []string) {
	for _, file := range paths {
		switch {
		case readByAll(file):
			writeField(h, file, t.ids[file])
		case t.ids[file] == missing:
			writeField(h, file, missing)
		default:
			writeField(h, file)
		}
	}
	writeField(h, "end")
}

// writeFiles hashes each of paths with its content, then where the list ends.
func (t treeContent) writeFiles(h hash.Hash, paths []string) {
	for _, file := range paths {
		writeField(h, file, t.ids[file])
	}
	writeField(h, "end")
}

// volatileEnv are the variables that name a run's own temporary files or
// its moment, whose content the tree's hashes already stand for.
var volatileEnv = []string{
	walkfs.TrackedFilesEnv, comments.ViewsEnv, checkkit.ScopeFileEnv, lang.TestScanEnv, changedFilesEnv,
	"FITNESS_STAGED_FILES", checkkit.NetworkEnv, deadlineEnv, "FITNESS_CACHE_DIR", noCacheEnv,
	"FITNESS_PUSH_PLANS_FILE", "FITNESS_PUSH_BRANCHES",
}

// sharedInputs hashes what every check of the run receives alike: the
// arguments, and each variable that steers a check or finds its tools.
func sharedInputs(passthrough, env []string) string {
	h := sha256.New()
	writeField(h, passthrough...)
	kept := slices.DeleteFunc(slices.Clone(env), func(entry string) bool { return !steers(entry) })
	slices.Sort(kept)
	writeField(h, kept...)
	return hex.EncodeToString(h.Sum(nil))
}

// steers reports whether an env entry may change a check's verdict and
// names no file of the run's own.
func steers(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	prefixed := strings.HasPrefix(name, "FITNESS_") || strings.HasPrefix(name, "GIT_")
	return (prefixed || name == "PATH" || name == "HOME") && !slices.Contains(volatileEnv, name)
}

// writeField hashes each field with its length, so no two lists of fields
// hash alike.
func writeField(h hash.Hash, fields ...string) {
	var buf []byte
	for _, field := range fields {
		buf = strconv.AppendInt(buf[:0], int64(len(field)), 10)
		buf = append(append(append(buf, ':'), field...), ',')
		h.Write(buf)
	}
}
