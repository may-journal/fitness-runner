package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/comments"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/lang"
	"github.com/may-journal/fitness-runner/go/pkg/par"
	"github.com/may-journal/fitness-runner/go/pkg/walkfs"
)

// noCacheEnv, when set, makes a run start every check, reusing no pass.
const noCacheEnv = "FITNESS_NO_CACHE"

// passAge is how long a clean pass may be reused. A tool outside the repo,
// such as a linter, may change under a check without any input changing.
const passAge = 24 * time.Hour

// savedPass is one check's last clean pass: the hash of its inputs then,
// the files it judged, and when it ran.
type savedPass struct {
	Key          string `json:"key"`
	FilesChecked int    `json:"filesChecked"`
	At           int64  `json:"at"`
}

// savedPasses are one repo's clean passes, by check name.
type savedPasses struct {
	Checks map[string]savedPass `json:"checks"`
}

// passCache reuses clean passes within one stage of a local run. keys maps
// each check that may reuse one to the hash of its inputs now.
type passCache struct {
	file  string
	saved savedPasses
	keys  map[string]string
}

// reusePasses marks each check whose inputs hash as they did at its last
// clean pass, so the pool starts no process for it. The cache it returns
// keeps the passes of the checks that do run.
func reusePasses(root string, checks []resolved, passthrough, env []string, tracked walkfs.Shared) ([]resolved, passCache) {
	cache := openPasses(root, tracked)
	if cache.file == "" {
		return checks, cache
	}
	cache.keys = inputKeys(root, checks, passthrough, env, tracked.Paths)
	marked := slices.Clone(checks)
	for i, c := range marked {
		marked[i].reused = cache.standing(c.name)
	}
	return marked, cache
}

// openPasses reads root's saved passes, or returns a cache with no file
// when this run reuses none.
func openPasses(root string, tracked walkfs.Shared) passCache {
	cache := passCache{keys: map[string]string{}, saved: savedPasses{Checks: map[string]savedPass{}}}
	dir, err := distribution.CacheDir()
	if err != nil || !reusesPasses(tracked) {
		return cache
	}
	sum := sha256.Sum256([]byte(root))
	cache.file = filepath.Join(dir, distribution.ResultsFolder, hex.EncodeToString(sum[:])+".json")
	raw, _ := os.ReadFile(cache.file)
	var saved savedPasses
	if json.Unmarshal(raw, &saved) == nil && saved.Checks != nil {
		cache.saved = saved
	}
	return cache
}

// standing returns the saved pass of the check called name when its key
// still matches and the pass is young enough, else nil.
func (p passCache) standing(name string) *savedPass {
	pass, ok := p.saved.Checks[name]
	fresh := time.Since(time.Unix(pass.At, 0)) < passAge
	if key := p.keys[name]; !ok || key == "" || pass.Key != key || !fresh {
		return nil
	}
	return &pass
}

// reusesPasses reports whether this run may reuse a pass at all. A run in
// GitHub Actions, with noCacheEnv set, or of one check never does.
func reusesPasses(tracked walkfs.Shared) bool {
	return !isGitHubActions() && os.Getenv(noCacheEnv) == "" && tracked.Env != nil
}

// keep saves the clean pass of each check that ran with a key. It drops
// the saved pass of one that ran and did not pass cleanly.
func (p passCache) keep(checks []resolved, outcomes []outcome) {
	changed := 0
	for i, c := range checks {
		if p.keys[c.name] != "" && c.reused == nil {
			changed += p.record(c.name, outcomes[i])
		}
	}
	if changed > 0 {
		p.write()
	}
}

// write saves the passes to the cache's file. A failed write only costs
// the next run its reuse.
func (p passCache) write() {
	raw, err := json.Marshal(p.saved)
	if err == nil && os.MkdirAll(filepath.Dir(p.file), 0o700) == nil {
		replaceFile(p.file, raw)
	}
}

// record saves o as the pass of the check called name when it is clean,
// and drops any saved pass otherwise. It counts the passes it changed.
func (p passCache) record(name string, o outcome) int {
	if cleanPass(o) {
		p.saved.Checks[name] = savedPass{Key: p.keys[name], FilesChecked: o.res.FilesChecked, At: time.Now().Unix()}
		return 1
	}
	before := len(p.saved.Checks)
	delete(p.saved.Checks, name)
	return before - len(p.saved.Checks)
}

// cleanPass reports whether a check ran to a pass with nothing to show
// again: no error, note or line on stderr.
func cleanPass(o outcome) bool {
	return ranToExit(o) && o.exit == 0 && o.res.Ok && silent(o)
}

// ranToExit reports whether the check started and ended on its own.
func ranToExit(o outcome) bool {
	stopped := o.timedOut || o.cut || o.neverStarted
	return o.startErr == "" && o.crashed == "" && !stopped
}

// silent reports whether the check's result and stderr hold nothing.
func silent(o outcome) bool {
	said := len(o.res.Errors) + len(o.res.Info) + len(o.res.Findings)
	return said == 0 && o.stderr.text() == ""
}

// reusedOutcome is the outcome of a check whose saved pass stands.
func reusedOutcome(pass *savedPass, stderr *stream) outcome {
	return outcome{res: checkkit.Pass(pass.FilesChecked), stderr: stderr, ended: time.Now()}
}

// started are the checks a stage starts a process for.
func started(checks []resolved) []resolved {
	return slices.DeleteFunc(slices.Clone(checks), func(c resolved) bool { return c.reused != nil })
}

// reusable reports whether c's verdict follows only what a run can hash.
// The Reused passes section of docs/check-protocol.md lists what never is.
func reusable(c resolved) bool {
	opted := c.desc.Cache == checkkit.CacheNever || stageOf(c) == checkkit.StageTests
	if opted || c.describeErr != "" || c.pending {
		return false
	}
	return !slices.ContainsFunc(checkkit.Effective(c.desc).Requires, func(r checkkit.Requirement) bool {
		return r != checkkit.RequiresRepo
	})
}

// treeStamps are the size, time and inode of the files a run can read,
// which stand for their content. It also holds the hashes built from them.
type treeStamps struct {
	root    string
	tracked []string
	stamps  map[string]string
	// whole hashes every tracked file's stamp, and names their paths alone.
	whole, names string
	scoped       []string
	isScoped     bool
	staged       []string
}

// inputKeys hashes the inputs of each reusable check, as the Reused passes
// section of docs/check-protocol.md lists them.
func inputKeys(root string, checks []resolved, passthrough, env, tracked []string) map[string]string {
	var able []resolved
	for _, c := range checks {
		if reusable(c) {
			able = append(able, c)
		}
	}
	if len(able) == 0 {
		return map[string]string{}
	}
	tree := stampTree(root, tracked, env)
	shared := sharedInputs(passthrough, env)
	keys := par.Map(len(able), 0, func(i int) string { return tree.keyOf(able[i], shared) })
	out := make(map[string]string, len(able))
	for i, c := range able {
		out[c.name] = keys[i]
	}
	return out
}

// stampTree stats the tracked files and the run's own, side by side.
func stampTree(root string, tracked, env []string) treeStamps {
	t := treeStamps{root: root, tracked: tracked, stamps: map[string]string{}}
	t.scoped = scopedFiles(env)
	t.isScoped = t.scoped != nil
	for _, entry := range env {
		if list, ok := strings.CutPrefix(entry, "FITNESS_STAGED_FILES="); ok {
			t.staged = lines(list)
		}
	}
	paths := slices.Concat(tracked, t.scoped, t.staged, []string{conf.FileName})
	stamps := par.Map(len(paths), 0, func(i int) string { return stampOf(root, paths[i]) })
	for i, path := range paths {
		t.stamps[path] = stamps[i]
	}
	whole, names := sha256.New(), sha256.New()
	for _, path := range tracked {
		writeField(whole, path, t.stamps[path])
		writeField(names, path)
	}
	t.whole, t.names = hex.EncodeToString(whole.Sum(nil)), hex.EncodeToString(names.Sum(nil))
	return t
}

// stampOf names one file's content by its size, time, mode and inode, or
// says that it is missing.
func stampOf(root, rel string) string {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "missing"
	}
	var inode uint64
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		inode = st.Ino
	}
	return fmt.Sprintf("%d:%d:%o:%d", info.Size(), info.ModTime().UnixNano(), info.Mode(), inode)
}

// keyOf hashes c's inputs, or returns "" when its program has no stamp, as
// a script has none.
func (t treeStamps) keyOf(c resolved, shared string) string {
	slot, stamped := slotFor(c.prog)
	desc, err := json.Marshal(c.desc)
	patterns, patternErr := checkkit.PatternsOf(c.desc)
	if !stamped || err != nil || patternErr != nil {
		return ""
	}
	h := sha256.New()
	writeField(h, "pass 1", version, fmt.Sprint(checkkit.Protocol), c.name, c.prog.Path, c.prog.Name, string(desc), shared)
	writeField(h, fmt.Sprint(slot.stamp.Size, slot.stamp.Mod, slot.stamp.Inode), strings.Join(checkDirEnv(c.name), "\n"))
	writeField(h, fmt.Sprint(t.isScoped), t.names, t.stamps[conf.FileName])
	t.writeRead(h, c, &patterns)
	return hex.EncodeToString(h.Sum(nil))
}

// writeRead hashes the files c reads. A check requiring repo, or with no
// pattern, reads every tracked file, and any other the run's files its
// patterns find.
func (t treeStamps) writeRead(h hash.Hash, c resolved, patterns *checkkit.Patterns) {
	read := t.tracked
	if t.isScoped {
		read = t.scoped
	}
	if checkkit.Requiring(checkkit.Effective(c.desc), checkkit.RequiresRepo) || !patterns.Filters() {
		writeField(h, "repo", t.whole)
		patterns = nil
	}
	t.writeFiles(h, read, patterns)
	t.writeFiles(h, t.staged, patterns)
}

// writeFiles hashes each of paths that reaches patterns, or every one for
// nil patterns, with its stamp, and then where the list ends.
func (t treeStamps) writeFiles(h hash.Hash, paths []string, patterns *checkkit.Patterns) {
	for _, path := range paths {
		if patterns == nil || patterns.Matches(path) {
			writeField(h, path, t.stamps[path])
		}
	}
	writeField(h, "end")
}

// volatileEnv are the variables that name a run's own temporary files or
// its moment, whose content the tree's stamps already stand for.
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
	for _, field := range fields {
		fmt.Fprintf(h, "%d:%s,", len(field), field)
	}
}
