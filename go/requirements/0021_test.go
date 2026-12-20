package requirements

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// pinnedBundle is the config that pins the bundle at its current major.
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
			sees(t, out, code, 1, `checkVersions pins todo-free alone, but every check downloads in one bundle; pin the bundle with "*", such as {"*": "v1"}`)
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
