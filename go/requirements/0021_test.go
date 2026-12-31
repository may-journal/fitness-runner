package requirements

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pinnedBundle is the config that pins the bundle at the fixture's major.
const pinnedBundle = `{"checkVersions": {"*": "v1"}}`

func Test0021_1(t *testing.T) {
	cases{
		{"a repo pinning `\"*\": \"v1\"`, a release index listing a bundle of three checks, and an empty cache", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			cache, pids := t.TempDir(), filepath.Join(t.TempDir(), "pids")
			b.record(t, cache)
			repo := repoBundlePinned(t, pinnedBundle)
			out, code := runPinnedBundle(t, repo, cache, pids, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "downloaded bundle "+versionBundles+" with 3 checks", "todo.md: holds a TODO")
			absentText(t, out, "downloading fitness-check-")
			oneProcessBundles(t, pids, out)
			again, code := runPinnedBundle(t, repo, cache, pids, "--policy=external", "--all", checksBundles)
			sees(t, again, code, 1, "todo.md: holds a TODO")
			absentText(t, again, "downloaded bundle")
			if got := b.downloaded(); got != 1 {
				t.Errorf("two runs must download the bundle once, got %d downloads:\n%s\n%s", got, out, again)
			}
			set, code := runPinnedBundle(t, repo, cache, pids, "prefetch")
			sees(t, set, code, 0, "installed 3 checks in ")
			link := filepath.Join(installedInInstall.FindStringSubmatch(set)[2], "fitness-check-todo-free")
			alone, code := execute(t, func() *exec.Cmd { return exec.Command(link, "--root", repo) })
			sees(t, alone, code, 1, `"errors":["todo.md: holds a TODO"]`)
		}},
	}.run(t)
}

func Test0021_2(t *testing.T) {
	cases{
		{"a repo pinning `todo-free` alone, and a release index listing a bundle", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			cache := t.TempDir()
			serveIndexedBundle(t, dir).record(t, cache)
			loose := repoBundlePinned(t, `{"checkVersions": {"todo-free": "v1"}}`)
			out, code := runPinnedBundle(t, loose, cache, filepath.Join(t.TempDir(), "pids"), "check-versions")
			sees(t, out, code, 1, `checkVersions pins todo-free alone, but every check downloads in one bundle; pin the bundle with "*", such as {"*": "v2"}`)
		}},
	}.run(t)
}

func Test0021_3(t *testing.T) {
	cases{
		{"a repo pinning the bundle, and a fresh cache holding only the bundle and the index a CI cache restores", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			first, pids := t.TempDir(), filepath.Join(t.TempDir(), "pids")
			b.record(t, first)
			repo := repoBundlePinned(t, pinnedBundle)
			_, _ = runPinnedBundle(t, repo, first, pids, "prefetch")
			restored := t.TempDir()
			mustDo(t, os.CopyFS(filepath.Join(restored, "checks"), os.DirFS(filepath.Join(first, "checks"))))
			b.record(t, restored)
			out, code := runPinnedBundle(t, repo, restored, pids, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "todo.md: holds a TODO")
			absentText(t, out, "downloaded bundle")
			if got := b.downloaded(); got != 1 {
				t.Errorf("a restored bundle of the current version must download nothing, got %d downloads in all:\n%s", got, out)
			}
		}},
		{"the fitness-install action, when the release index lists a bundle of two majors", func(t *testing.T) {
			t.Parallel()
			index := `{"format":1,"checks":{},"bundle":{"latest":"2.0.0","majors":{"1":"1.4.0","2":"2.0.0"},"versions":{}}}`
			rp := standIn(t, map[string][]response{"curl": {{Match: []string{"index.json"}, Stdout: index}}})
			keys := scriptCIFetch(t, "index-key", append(rp.env, "RUNNER_OS=Linux", "RUNNER_ARCH=ARM64", "GITHUB_JOB=check")...)
			if want := "fitness-checks-Linux-ARM64-bundle-1.4.0-2.0.0-"; keys["index"] != want || keys["job"] != want+"check-" {
				t.Errorf("the checks cache must save and restore the bundle under keys naming its version, want index key %q, got %q", want, keys)
			}
		}},
	}.run(t)
}

func Test0021_4(t *testing.T) {
	cases{
		{"a repo pinning `\"*\": \"v2\"`, and a release index whose bundle has only major 1", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			cache := t.TempDir()
			b.record(t, cache)
			repo := repoBundlePinned(t, `{"checkVersions": {"*": "v2"}}`)
			out, code := runPinnedBundle(t, repo, cache, filepath.Join(t.TempDir(), "pids"), "prefetch")
			sees(t, out, code, 1, "the fitness-checks release index lists no bundle for v2; it lists majors 1")
			absentText(t, out, "downloading fitness-check-")
			if got := b.downloaded(); got != 0 {
				t.Errorf("a major the bundle lacks must download nothing, got %d bundle downloads:\n%s", got, out)
			}
		}},
	}.run(t)
}

func Test0021_5(t *testing.T) {
	newer := "fitness: this repo runs the v1 checks, and v2 is out, so it gets no new checks; set \"checkVersions\": {\"*\": \"v2\"} in .fitnessrc.json"
	cases{
		{"0021.5.1 a run names the newer major once", func(t *testing.T) {
			t.Parallel()
			out, code := olderMajor(t, "v1", "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, newer, "todo.md: holds a TODO")
			if got := strings.Count(out, "v2 is out"); got != 1 {
				t.Errorf("one run must name the newer major once, got %d:\n%s", got, out)
			}
		}},
		{"0021.5.2 a run that passes still passes", func(t *testing.T) {
			t.Parallel()
			out, code := olderMajor(t, "v1", "prefetch")
			sees(t, out, code, 0, newer, "installed 3 checks in ")
		}},
		{"0021.5.3 an exact pin", func(t *testing.T) {
			t.Parallel()
			out, code := olderMajor(t, versionBundles, "prefetch")
			sees(t, out, code, 0, "installed 3 checks in ")
			absentText(t, out, "is out")
		}},
	}.run(t)
}

// olderMajor runs fitness in a repo pinning its checks to pin. The release
// index lists major 2 beside the fixture's major 1.
func olderMajor(t *testing.T, pin string, args ...string) (string, int) {
	t.Helper()
	dir, _ := buildBundles(t)
	b := serveIndexedBundle(t, dir)
	var index map[string]any
	mustDo(t, json.Unmarshal(b.index(t, versionBundles), &index))
	listed := index["bundle"].(map[string]any)
	listed["latest"] = "2.0.0"
	listed["majors"].(map[string]any)["2"] = "2.0.0"
	raw, err := json.Marshal(index)
	mustDo(t, err)
	cache := t.TempDir()
	b.recordAt(t, cache, raw, time.Now())
	return runPinnedBundle(t, repoBundlePinned(t, `{"checkVersions": {"*": "`+pin+`"}}`), cache, filepath.Join(t.TempDir(), "pids"), args...)
}

func Test0021_6(t *testing.T) {
	cases{
		{"0021.6.1 a repo with no pin", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", nil), nil, "check-versions")
			sees(t, out, code, 0, "cspell v2\n")
		}},
		{"0021.6.3 a checks repo that has released only an older major", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			cache := t.TempDir()
			serveIndexedBundle(t, dir).record(t, cache)
			out, code := runPinnedBundle(t, repoBundlePinned(t, "{}"), cache, filepath.Join(t.TempDir(), "pids"), "prefetch")
			sees(t, out, code, 0, "downloaded bundle "+versionBundles+" with 3 checks")
		}},
		{"0021.6.2 the default is the newest major that fitness-checks has released", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", nil), []string{"FITNESS_CHECKS_DIR="}, "prefetch")
			sees(t, out, code, 0, "installed ")
			absentText(t, out, "is out")
		}},
	}.run(t)
}
