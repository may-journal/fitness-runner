package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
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
	cache.keys = inputKeys(root, checks, passthrough, env, tracked)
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
	return mayReuse() && tracked.Env != nil
}

// mayReuse reports whether this process may reuse a pass: it runs outside
// GitHub Actions and noCacheEnv is unset.
func mayReuse() bool {
	return !isGitHubActions() && os.Getenv(noCacheEnv) == ""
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
	return readsOnlyFiles(checkkit.Effective(c.desc))
}

// readsOnlyFiles reports whether d requires nothing but the repo, and
// reads no commit message or history.
func readsOnlyFiles(d checkkit.Describe) bool {
	return !checkkit.JudgesGit(d) && !slices.ContainsFunc(d.Requires, func(r checkkit.Requirement) bool {
		return r != checkkit.RequiresRepo
	})
}
