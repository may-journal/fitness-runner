package requirements

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func Test0002_1(t *testing.T) {
	cases{
		{"a repo whose `.fitnessrc.json` sets no `checkVersions`, or an empty one: it prints each check with its pin", func(t *testing.T) {
			t.Parallel()
			for _, config := range []string{"{}", `{"checkVersions": {}}`} {
				out, code := fitness(t, example(t, "happyRepo", map[string]string{".fitnessrc.json": config}), nil, "check-versions")
				sees(t, out, code, 0, "markdown-links v1\n", "gofmt v1\n")
				if strings.Contains(out, "local-branch") {
					t.Errorf("the engine judges local-branch, so no install pins it:\n%s", out)
				}
			}
		}},
		{"a repo whose `checkVersions` pins one check to a release and one to a major", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": `{"checkVersions": {"markdown-links": "v1.0.0", "gofmt": "v1"}}`})
			out, code := fitness(t, repo, unbundledCache(t), "check-versions")
			sees(t, out, code, 0, "gofmt v1\nmarkdown-links v1.0.0\n")
			if lines := strings.Count(strings.TrimSpace(pinLinesPins(out)), "\n") + 1; lines != 2 {
				t.Errorf("want exactly the two pinned checks, got %d lines:\n%s", lines, out)
			}
		}},
		{"a repo whose `checkVersions` holds a malformed pin or name, or pins a check the engine runs", func(t *testing.T) {
			t.Parallel()
			for config, want := range map[string]string{
				`{"checkVersions": {"gofmt": "1.0"}}`:       `checkVersions pins gofmt to "1.0"; use a major such as v1 or a release such as v1.2.3`,
				`{"checkVersions": {"local-branch": "v1"}}`: "checkVersions pins local-branch, which runs inside the engine, so remove it",
				`{"checkVersions": {"No Check": "v1"}}`:     "checkVersions names \"No Check\", which is no check name; `fitness list` names them",
			} {
				out, code := fitness(t, example(t, "happyRepo", map[string]string{".fitnessrc.json": config}), nil, "check-versions")
				sees(t, out, code, 1, want)
			}
		}},
		{"a repo whose `checkVersions` pins `*` to a major and one check to a release", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": `{"checkVersions": {"*": "v1", "gofmt": "v1.0.0"}}`})
			out, code := fitness(t, repo, unbundledCache(t), "check-versions")
			sees(t, out, code, 0, "markdown-links v1\n", "gofmt v1.0.0\n")
			if strings.Contains(out, "* v1") || strings.Contains(out, "local-branch") {
				t.Errorf("a * pin must spread over every released check and print no * line:\n%s", out)
			}
		}},
		{"a repo whose `checkVersions` pins `*`, behind a proxy that never answers, with no recorded or embedded release index", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": `{"checkVersions": {"*": "v1"}}`})
			env := []string{"FITNESS_CACHE_DIR=" + t.TempDir(), "HTTPS_PROXY=" + silentListener(t), "NO_PROXY=", "no_proxy="}
			// A release embeds the index, so only a source build has none.
			out, code := runDiscovery(t, bundleEmbedding(t, nil), repo, env, "check-versions")
			sees(t, out, code, 1, "read the fitness-checks release index", "so no check installs")
		}},
	}.run(t)
}

func Test0002_2(t *testing.T) {
	cases{
		{"a repo pinning the bundle to a major, then one pinning its release", func(t *testing.T) {
			t.Parallel()
			b, env := bundledInstall(t)
			out, code := fiRun(t, repoBundlePinned(t, pinnedBundle), env, "--with-checks", "--install-only")
			sees(t, out, code, 0, "downloaded bundle "+versionBundles+" with 3 checks", "installed 3 checks in ")
			dir := installedInInstall.FindStringSubmatch(out)[2]
			entries, err := os.ReadDir(dir)
			mustDo(t, err)
			names := slices.Collect(func(yield func(string) bool) {
				for _, e := range entries {
					yield(e.Name())
				}
			})
			if !slices.Equal(names, []string{"fitness-check-crashes", "fitness-check-go-count", "fitness-check-todo-free"}) {
				t.Fatalf("the folder must link exactly the bundle's three checks, got %q", names)
			}
			described, code := execute(t, func() *exec.Cmd { return exec.Command(filepath.Join(dir, "fitness-check-todo-free"), "--describe") })
			sees(t, described, code, 0, `"name":"todo-free"`)
			exact := repoBundlePinned(t, `{"checkVersions": {"*": "`+versionBundles+`"}}`)
			again, code := fiRun(t, exact, env, "--with-checks", "--install-only")
			sees(t, again, code, 0, "installed 3 checks in "+dir)
			absentText(t, again, "downloaded bundle")
			if got := b.downloaded(); got != 1 {
				t.Errorf("a second install must reuse the cached bundle, got %d downloads:\n%s", got, again)
			}
		}},
		{"a repo pinning the bundle, and GitHub refuses the latest release lookup", func(t *testing.T) {
			t.Parallel()
			b, cache := bundledInstall(t)
			stale := fmt.Sprintf(`{"tag":"v%s","checked":%q}`, rlCandidate(t), time.Now().Add(-time.Hour).Format(time.RFC3339))
			mustDo(t, os.WriteFile(filepath.Join(cacheDir(cache), "latest-release.json"), []byte(stale), 0o600))
			env := append(cache, rlReleases(t, http.StatusForbidden, "").env...)
			out, code := fiRun(t, repoBundlePinned(t, pinnedBundle), env, "--with-checks", "--version", "latest", "--install-only")
			sees(t, out, code, 1, "GitHub did not answer the release lookup, so no check installs")
			if got := b.requests(); got != 0 {
				t.Errorf("after an unanswered lookup the installer must ask for no bundle, asked %d times:\n%s", got, out)
			}
		}},
		{"a repo pinning the bundle, none cached, behind a proxy that never answers", func(t *testing.T) {
			t.Parallel()
			b, cache := bundledInstall(t)
			b.recordAt(t, cacheDir(cache), b.index(t, versionBundles), time.Now().Add(-time.Hour))
			repo := repoBundlePinned(t, pinnedBundle)
			// The engine unpacks into the cache first, so only the check install is timed.
			_, _ = fiRun(t, t.TempDir(), cache, "--install-only")
			env := append(cache, "HTTPS_PROXY="+silentListener(t), "NO_PROXY=", "no_proxy=")
			start := time.Now()
			out, code := fiRun(t, repo, env, "--with-checks", "--install-only")
			sees(t, out, code, 1, "GitHub did not answer, so bundle "+versionBundles+" of the checks does not download")
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("behind a silent proxy the check install must give up within 5s, took %s:\n%s", took, out)
			}
			start = time.Now()
			again, _ := fiRun(t, repo, env, "--with-checks", "--install-only")
			if took := time.Since(start); took > 3*time.Second || strings.Contains(again, "for the check release index") {
				t.Errorf("a second install within the minute must not ask the silent index again, took %s:\n%s", took, again)
			}
			if got := b.requests(); got != 0 {
				t.Errorf("offline, the installer must ask for no bundle, asked %d times:\n%s\n%s", got, out, again)
			}
		}},
		{"a repo pinning no check behind a silent proxy, and one pinning the bundle, with `FITNESS_WITH_CHECKS=pinned` as hooks set it", func(t *testing.T) {
			t.Parallel()
			_, cache := bundledInstall(t)
			env := append(cache, "FITNESS_WITH_CHECKS=pinned")
			silent := append(slices.Clone(env), "HTTPS_PROXY="+silentListener(t), "NO_PROXY=", "no_proxy=")
			out, code := fiRun(t, example(t, "happyRepo", nil), silent, "--install-only")
			sees(t, out, code, 0)
			if strings.Contains(out, "asking ") || strings.Contains(out, "installed") {
				t.Errorf("behind a silent proxy, a repo that pins no check must read nothing for checks:\n%s", out)
			}
			out, code = fiRun(t, repoBundlePinned(t, pinnedBundle), env, "--install-only")
			sees(t, out, code, 0, "installed 3 checks in ")
		}},
		{"a repo pinning the published bundle, with files that break two of its checks", func(t *testing.T) {
			t.Parallel()
			checks := "--checks=markdown-links,markdown-no-bold-italic,markdown-filename-kebab-case"
			repo := pinnedInstall(t, `{"*": "v1"}`)
			commit(t, repo, map[string]string{"guide.md": "# Guide\n\nSee [the steps](missing.md) and **this**.\n"}, "docs(guide): add a guide")
			builtIn, code := fiRun(t, repo, nil, "--", "--policy=external", "--all", checks)
			sees(t, builtIn, code, 1, "missing.md", "disallowed **bold**")
			for _, run := range [][]string{{"--no-builtins"}, nil} {
				clean, code := fiRun(t, repo, []string{"FITNESS_CHECKS_DIR="}, append(append([]string{"--with-checks", "--"}, run...), "--policy=external", "--all", checks)...)
				sees(t, clean, code, 1)
				if !installedInInstall.MatchString(clean) {
					t.Errorf("the install must name the folder of its checks:\n%s", clean)
				}
				if got, want := resultsClean(clean), resultsClean(builtIn); got != want {
					t.Errorf("the installed bundle must judge as the built-ins do\nclean:\n%s\nbuilt-in:\n%s", got, want)
				}
				absentText(t, clean, "replaces the built-in")
			}
		}},
		{"a cached install with a damaged check binary", func(t *testing.T) {
			t.Parallel()
			env := fiPrivateCache(t)
			first, _ := fiRun(t, t.TempDir(), env, "--install-only")
			again, _ := fiRun(t, t.TempDir(), env, "--install-only")
			if fiLastLine(first) != fiLastLine(again) {
				t.Fatalf("an intact cache was not reused: %q then %q", fiLastLine(first), fiLastLine(again))
			}
			write(t, fiLastLine(first), map[string]string{"fitness-check-markdown-filename-kebab-case": "damaged\n"})
			out, code := fitness(t, example(t, "happyRepo", nil), env, "markdown-filename-kebab-case")
			sees(t, out, code, 0, "All 1 checks passed")
		}},
	}.run(t)
}

// bundledInstall serves the fixture bundle and records a fresh index
// listing it in a private cache. It returns the server and the cache's
// environment, which hands down no checks.
func bundledInstall(t *testing.T) (*indexedBundle, []string) {
	t.Helper()
	dir, _ := buildBundles(t)
	b := serveIndexedBundle(t, dir)
	cache := fiPrivateCache(t)
	b.record(t, cacheDir(cache))
	return b, append(cache, "FITNESS_CHECKS_DIR=")
}

// cacheDir is the cache folder the first entry of env names.
func cacheDir(env []string) string {
	return strings.TrimPrefix(env[0], "FITNESS_CACHE_DIR=")
}

func Test0002_3(t *testing.T) {
	cases{
		{"check programs in the `FITNESS_CHECKS_DIR` folder, beside fitness and on `PATH`", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			bundle, configured, onPath := bundleDiscovery(t), t.TempDir(), t.TempDir()
			where := func(name, place string) string {
				return scriptDiscovery(`{"name":"`+name+`"}`, name+" ran from "+place)
			}
			write(t, configured, map[string]string{"fitness-check-first": where("first", "the configured folder")})
			write(t, bundle, map[string]string{
				"fitness-check-first":  where("first", "beside fitness"),
				"fitness-check-second": where("second", "beside fitness"),
			})
			write(t, onPath, map[string]string{
				"fitness-check-first":  where("first", "PATH"),
				"fitness-check-second": where("second", "PATH"),
				"fitness-check-third":  where("third", "PATH"),
			})
			env := []string{"FITNESS_CHECKS_DIR=" + configured, "PATH=" + onPath + string(os.PathListSeparator) + os.Getenv("PATH")}
			out, code := runDiscovery(t, bundle, repo, env, "--policy=external", "--checks=first,second,third")
			sees(t, out, code, 1, "first ran from the configured folder", "second ran from beside fitness", "third ran from PATH")
			describe, code := execute(t, func() *exec.Cmd {
				return exec.Command(filepath.Join(installOnly(t), "fitness-check-local-branch"), "--describe")
			})
			sees(t, describe, code, 0, `"name":"local-branch"`, `"protocol":1`)
		}},
		{"an installed check whose `--describe` reports protocol 2, and one that reports none", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			bundle := bundleDiscovery(t)
			write(t, bundle, map[string]string{
				"fitness-check-newer": scriptDiscovery(`{"name":"newer","protocol":2}`, "newer ran"),
				"fitness-check-older": "#!/bin/sh\n[ \"$FITNESS_PROTOCOL\" = 1 ] || exit 2\n[ \"$1\" = --describe ] && { echo '{\"name\":\"older\"}'; exit 0; }\n" +
					"echo '{\"ok\":true,\"filesChecked\":1}'\n",
			})
			out, code := runDiscovery(t, bundle, repo, nil, "--policy=external", "--checks=older,newer")
			sees(t, out, code, 1, "check newer speaks check protocol 2, but this fitness speaks protocol 1; reinstall it: go install github.com/may-journal/fitness-checks/cmd/fitness-check-newer@latest")
			if strings.Contains(out, "newer ran") {
				t.Errorf("a check of another protocol must not run:\n%s", out)
			}
			out, code = runDiscovery(t, bundle, repo, nil, "older")
			sees(t, out, code, 0, "All 1 checks passed")
		}},
		{"a compiled check program, then another program put under its name", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			bundle := bundleDiscovery(t)
			env := []string{"FITNESS_CACHE_DIR=" + t.TempDir()}
			listed := func() string {
				out, code := runDiscovery(t, bundle, repo, env, "list")
				sees(t, out, code, 0, "swap")
				for _, row := range strings.Split(out, "\n") {
					if strings.HasPrefix(row, "swap ") {
						return row
					}
				}
				return out
			}
			first := placeCompiled(t, bundle, "swap", "todo-free")
			for range 2 {
				if row := listed(); !strings.Contains(row, first) {
					t.Errorf("the list must describe swap as its program does, %q:\n%s", first, row)
				}
			}
			second := placeCompiled(t, bundle, "swap", "go-count")
			describedAnew(t, listed(), second, first)
			script := "A script took its place."
			placeScript(t, bundle, "swap", script)
			describedAnew(t, listed(), script, second)
		}},
		{"one installed check", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			bundle := bundleDiscovery(t)
			write(t, bundle, map[string]string{"fitness-check-only": scriptDiscovery(`{"name":"only"}`, "only ran")})
			out, code := runDiscovery(t, bundle, repo, nil, "--no-builtins", "--policy=external", "--all")
			sees(t, out, code, 1, "only ran", "0 of 1 checks passed")
			for _, selected := range [][]string{{"markdown-links"}, {"check", "markdown-links"}} {
				out, code = runDiscovery(t, bundle, repo, nil, append([]string{"--no-builtins"}, selected...)...)
				sees(t, out, code, 1, "markdown-links is not installed; install it: go install github.com/may-journal/fitness-checks/cmd/fitness-check-markdown-links@latest")
			}
		}},
		{"an installed program for `local-branch`, whose judgment lives in the engine", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			bundle := bundleDiscovery(t)
			write(t, bundle, map[string]string{"fitness-check-local-branch": scriptDiscovery(`{"name":"local-branch"}`, "installed local-branch ran")})
			for _, args := range [][]string{{"local-branch"}, {"--no-builtins", "local-branch"}} {
				out, code := runDiscovery(t, bundle, repo, nil, args...)
				sees(t, out, code, 0, "fitness-check-local-branch declares the local-branch check, which fitness judges itself", "skipped")
				if strings.Contains(out, "installed local-branch ran") {
					t.Errorf("an installed local-branch cannot judge, so fitness must not run it:\n%s", out)
				}
			}
		}},
		{"a Go test that runs fitness, in a repo that `go-test` judges", func(t *testing.T) {
			t.Parallel()
			// The runner stands alone, so only FITNESS_CHECKS_DIR leads it to the checks.
			runner := filepath.Join(bundleDiscovery(t), "fitness")
			checks := goTestOnThisEngine(t)
			files := map[string]string{
				"go.mod":    "module example.com/m\n\ngo 1.22\n",
				"m_test.go": strings.Replace(innerDiscovery, "FRESH", strconv.FormatInt(time.Now().UnixNano(), 10), 1),
			}
			out, code := goTest(t, files, "FITNESS_CHECKS_DIR="+checks, "REQ_FITNESS="+runner)
			sees(t, out, code, 0, "All 1 checks passed")
		}},
		{"lists this module's Go dependencies of every engine file, for any platform, apart from `checks.go`, which links the check", func(t *testing.T) {
			t.Parallel()
			imports, builtIns := engineImportsFree(t)
			if builtIns == 0 {
				t.Fatal("checks.go links no check package, so the test cannot tell it from the engine")
			}
			if len(imports) == 0 {
				return
			}
			out := goListFree(t, append([]string{"-deps", "-f", `{{.ImportPath}}: {{join .Imports " "}}`}, imports...)...)
			for _, line := range strings.Split(out, "\n") {
				pkg, imported, _ := strings.Cut(line, ": ")
				for _, dep := range slices.DeleteFunc(strings.Fields(imported), func(p string) bool { return !checkPackageFree(p) }) {
					t.Errorf("engine package %s imports check package %s", pkg, dep)
				}
			}
		}},
	}.run(t)
}

func Test0002_4(t *testing.T) {
	cases{
		{"a repo pinning the bundle that breaks a check, and a home with no Fitness cache", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			repo := repoBundlePinned(t, pinnedBundle)
			engine := filepath.Join(installOnly(t), "fitness")
			env := cleanHomeFetch(t)
			// The home's cache holds only the index, which lives on GitHub.
			b.record(t, filepath.Join(strings.TrimPrefix(env[len(env)-1], "HOME="), ".cache", "fitness"))
			run := func() (string, int) {
				return execute(t, func() *exec.Cmd {
					cmd := exec.Command(engine, "--policy=external", "--all", checksBundles)
					cmd.Dir, cmd.Env = repo, env
					return cmd
				})
			}
			out, code := run()
			sees(t, out, code, 1, "downloaded bundle "+versionBundles, "todo.md: holds a TODO")
			again, code := run()
			sees(t, again, code, 1, "todo.md: holds a TODO")
			absentText(t, again, "downloaded bundle")
			if got := b.downloaded(); got != 1 {
				t.Errorf("a second run must reuse the cached bundle, got %d downloads:\n%s", got, again)
			}
			bare, code := execute(t, func() *exec.Cmd {
				cmd := exec.Command(engine, "--no-builtins", "--policy=external", "--all", checksBundles)
				cmd.Dir, cmd.Env = repo, cleanHomeFetch(t)
				return cmd
			})
			sees(t, bare, code, 1, "no check is installed, and --no-builtins turns the built-in checks off")
		}},
		{"the same repo, and the hooks' `FITNESS_WITH_CHECKS=pinned`", func(t *testing.T) {
			t.Parallel()
			b, cache := bundledInstall(t)
			out, code := fiRun(t, repoBundlePinned(t, pinnedBundle), append(cache, "FITNESS_WITH_CHECKS=pinned"), "--", "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "todo.md: holds a TODO")
			if got := b.downloaded(); got != 1 {
				t.Errorf("the hooks must download the bundle once, got %d downloads:\n%s", got, out)
			}
		}},
		{"the same repo, and a bundle download that does not match its index SHA-256", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			b.tampered = true
			cache, pids := t.TempDir(), filepath.Join(t.TempDir(), "pids")
			b.record(t, cache)
			out, code := runPinnedBundle(t, repoBundlePinned(t, pinnedBundle), cache, pids, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "check todo-free could not be fetched, so it judged nothing", "checksum mismatch", "this fails the run")
			if !strings.Contains(row(out, "todo-free"), "failed") {
				t.Errorf("a check a tampered bundle kept out must be a failed row, never a pass:\n%s", out)
			}
			absentText(t, out, "todo.md: holds a TODO")
			if _, err := os.Stat(pids); err == nil {
				t.Errorf("a bundle failing its SHA-256 must run no check:\n%s", out)
			}
		}},
		{"a repo pinning the bundle, a stale cached index, and a PR, behind a silent proxy", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			cache := t.TempDir()
			b.recordAt(t, cache, b.index(t, versionBundles), time.Now().Add(-time.Hour))
			rp := standIn(t, map[string][]response{"gh": {noChangelogPR}})
			pr := map[string]any{"number": 1, "title": "Say what the packages are for", "body": prPR(11)}
			env := append(actionsEvent(t, "pull_request", map[string]any{"action": "edited", "pull_request": pr}), rp.env...)
			env = append(env, "FITNESS_CACHE_DIR="+cache, "HTTPS_PROXY="+silentListener(t), "NO_PROXY=", "no_proxy=")
			out, _ := runDiscovery(t, bundleDiscovery(t), repoBundlePinned(t, pinnedBundle), env, "pr-check")
			if asked := strings.Count(out, "for the check release index"); asked != 1 {
				t.Errorf("pr-check must ask for the check release index once, asked %d times:\n%s", asked, out)
			}
		}},
	}.run(t)
}

func Test0002_5(t *testing.T) {
	cases{
		{"a repo pinning the bundle, none cached", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			cache, pids := t.TempDir(), filepath.Join(t.TempDir(), "pids")
			b.record(t, cache)
			out, code := runPinnedBundle(t, repoBundlePinned(t, pinnedBundle), cache, pids, "prefetch")
			sees(t, out, code, 0, "downloaded bundle "+versionBundles+" with 3 checks", "installed 3 checks in ")
			if _, err := os.Stat(pids); err == nil {
				t.Errorf("a prefetch must run no check:\n%s", out)
			}
		}},
		{"the same repo, and the hooks' `FITNESS_WITH_CHECKS=pinned`", func(t *testing.T) {
			t.Parallel()
			b, cache := bundledInstall(t)
			out, code := fiRun(t, repoBundlePinned(t, pinnedBundle), append(cache, "FITNESS_WITH_CHECKS=pinned"), "--", "config")
			sees(t, out, code, 0, "installed 3 checks in ")
			if got := b.downloaded(); got != 1 {
				t.Errorf("the hooks must download the bundle once, got %d downloads:\n%s", got, out)
			}
		}},
		{"a repo pinning every check, none installed, and a PR whose title is not a semantic commit", func(t *testing.T) {
			t.Parallel()
			rp := standIn(t, map[string][]response{"gh": {issuePR(t, 11, planPR("- [x] Write the tests."), "Plan"), noChangelogPR}})
			pr := map[string]any{"number": 1, "title": "Say what the packages are for", "body": prPR(11)}
			env := append(actionsEvent(t, "pull_request", map[string]any{"action": "edited", "pull_request": pr}), rp.env...)
			// An empty FITNESS_CHECKS_DIR hands down no checks, as on a contributor's machine.
			out, code := fitness(t, pinnedInstall(t, `{"*": "v1"}`), append(env, "FITNESS_CHECKS_DIR="), "pr-check")
			sees(t, out, code, 1, "type(scope): description")
			if strings.Contains(out, "no result from the check") {
				t.Errorf("pr-check judged the PR body without fetching its checks:\n%s", out)
			}
		}},
	}.run(t)
}

func Test0002_6(t *testing.T) {
	cases{
		{"a repo pinning the bundle, the bundle cached, and a release index recorded 40 days ago", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			cache, pids := t.TempDir(), filepath.Join(t.TempDir(), "pids")
			b.record(t, cache)
			repo := repoBundlePinned(t, pinnedBundle)
			out, code := runPinnedBundle(t, repo, cache, pids, "prefetch")
			sees(t, out, code, 0, "installed 3 checks in ")

			b.recordAt(t, cache, b.index(t, versionBundles), time.Now().Add(-40*24*time.Hour))
			silent := []string{"FITNESS_CACHE_DIR=" + cache, "HTTPS_PROXY=" + silentListener(t), "NO_PROXY=", "no_proxy="}
			out, code = runDiscovery(t, bundleDiscovery(t), repo, silent, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "GitHub did not answer the check release index", "so this run works offline against the index cached", "todo.md: holds a TODO")
			if got := b.downloaded(); got != 1 {
				t.Errorf("offline, the cached bundle must run with no download, got %d downloads:\n%s", got, out)
			}
		}},
		{"a repo pinning the bundle, none cached, and a stale release index", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			cache := t.TempDir()
			b.recordAt(t, cache, b.index(t, versionBundles), time.Now().Add(-time.Hour))
			silent := []string{"FITNESS_CACHE_DIR=" + cache, "HTTPS_PROXY=" + silentListener(t), "NO_PROXY=", "no_proxy="}
			out, code := runDiscovery(t, bundleDiscovery(t), repoBundlePinned(t, pinnedBundle), silent, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 0, "check todo-free could not be fetched, so it judged nothing: GitHub did not answer, so bundle "+versionBundles+" of the checks does not download")
			absentText(t, out, "todo.md: holds a TODO")
			if got := b.requests(); got != 0 {
				t.Errorf("offline, a run must ask for no bundle, asked %d times:\n%s", got, out)
			}
		}},
		{"a repo pinning the bundle, a fresh cache holding only a bundle a CI cache restores, newer than the release's embedded index, and GitHub silent", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			first, pids := t.TempDir(), filepath.Join(t.TempDir(), "pids")
			b.record(t, first)
			repo := repoBundlePinned(t, pinnedBundle)
			out, code := runPinnedBundle(t, repo, first, pids, "prefetch")
			sees(t, out, code, 0, "installed 3 checks in ")
			// The release embeds an older index, whose bundle the cache never held.
			older := b.index(t, "v1.2.2")
			fresh := func() []string {
				restored := t.TempDir()
				mustDo(t, os.CopyFS(filepath.Join(restored, "checks"), os.DirFS(filepath.Join(first, "checks"))))
				return []string{"FITNESS_CACHE_DIR=" + restored, "HTTPS_PROXY=" + silentListener(t), "NO_PROXY=", "no_proxy="}
			}
			out, code = runDiscovery(t, bundleEmbedding(t, older), repo, fresh(), "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "GitHub did not answer the check release index", "so this run works offline against the index embedded in this release", "todo.md: holds a TODO")
			if got := b.downloaded(); got != 1 {
				t.Errorf("a restored bundle must run with no download, got %d downloads:\n%s", got, out)
			}

			// A source build embeds no index, so the same run has nothing to resolve the pins with.
			out, code = runDiscovery(t, bundleEmbedding(t, nil), repo, fresh(), "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "read the fitness-checks release index", "so no check installs")
			absentText(t, out, "todo.md: holds a TODO")
		}},
		{"a repo pinning the bundle, the bundle cached, and a release index that stalls partway", func(t *testing.T) {
			t.Parallel()
			b, repo, cache := cachedBundle(t)
			b.recordAt(t, cache, b.index(t, versionBundles), time.Now().Add(-time.Hour))
			url, _ := cutIndex(t, b.index(t, versionBundles), stalls)
			out, code := runDiscovery(t, bundleReading(t, url, nil), repo, []string{"FITNESS_CACHE_DIR=" + cache}, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "GitHub did not answer the check release index", "so this run works offline against the index cached", "todo.md: holds a TODO")
		}},
		{"a repo pinning the bundle, only the bundle cached, and a release index that stalls partway", func(t *testing.T) {
			t.Parallel()
			b, repo, cache := cachedBundle(t)
			mustDo(t, os.Remove(filepath.Join(cache, "check-index.json")))
			url, _ := cutIndex(t, b.index(t, versionBundles), stalls)
			out, code := runDiscovery(t, bundleReading(t, url, b.index(t, versionBundles)), repo, []string{"FITNESS_CACHE_DIR=" + cache}, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "so this run works offline against the index embedded in this release", "todo.md: holds a TODO")
			if got := b.downloaded(); got != 1 {
				t.Errorf("the cached bundle must run with no new download, got %d downloads:\n%s", got, out)
			}
		}},
		{"a GitHub job with nothing cached, and a release index that stalls partway", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			b := serveIndexedBundle(t, dir)
			url, _ := cutIndex(t, b.index(t, versionBundles), stalls)
			env := []string{"FITNESS_CACHE_DIR=" + t.TempDir(), "CI=true", "GITHUB_ACTIONS=true"}
			out, code := runDiscovery(t, bundleReading(t, url, b.index(t, versionBundles)), repoBundlePinned(t, pinnedBundle), env, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "todo.md: holds a TODO")
			if got := b.downloaded(); got != 1 {
				t.Errorf("a GitHub job must download the bundle, got %d downloads:\n%s", got, out)
			}
		}},
		{"a repo pinning the bundle, the bundle cached, and a connection dropped partway through each index read", func(t *testing.T) {
			t.Parallel()
			b, repo, cache := cachedBundle(t)
			b.recordAt(t, cache, b.index(t, versionBundles), time.Now().Add(-time.Hour))
			url, asked := cutIndex(t, b.index(t, versionBundles), drops)
			out, code := runDiscovery(t, bundleReading(t, url, nil), repo, []string{"FITNESS_CACHE_DIR=" + cache}, "--policy=external", "--all", checksBundles)
			sees(t, out, code, 1, "the check release index read failed in a way that may pass, so it tries again", "so this run works offline against the index cached", "todo.md: holds a TODO")
			if got := asked(); got != 3 {
				t.Errorf("a dropped index read must be tried 3 times, got %d:\n%s", got, out)
			}
		}},
		{"a repo pinning the bundle, the bundle cached, and a release index GitHub sends whole but unusable", func(t *testing.T) {
			t.Parallel()
			b, repo, cache := cachedBundle(t)
			b.recordAt(t, cache, b.index(t, versionBundles), time.Now().Add(-time.Hour))
			runner := bundleReading(t, wholeIndexes(t, strings.Repeat(" ", 1<<20+1), "not JSON", `{"format": 2}`), nil)
			for _, why := range []string{"download exceeds 1048576 bytes", "invalid character", "the check release index has format 2"} {
				out, code := runDiscovery(t, runner, repo, []string{"FITNESS_CACHE_DIR=" + cache}, "--policy=external", "--all", checksBundles)
				sees(t, out, code, 1, why, "so no check installs")
				absentText(t, out, "works offline")
			}
		}},
	}.run(t)
}

func Test0002_7(t *testing.T) {
	cases{
		{"a cache where bundles, releases, local builds and sets went unused for 31 days, some still used or linked", func(t *testing.T) {
			t.Parallel()
			t.Run("only unused releases go", func(t *testing.T) {
				t.Parallel()
				c := prunableCache(t)
				out, code := pruneRun(t, c)
				sees(t, out, code, 1, "md-files ran", "fitness: pruned 5 cached engine and check releases unused for 30 days")
				present(t, out, c.kept...)
				gone(t, out, c.pruned...)
			})
			t.Run("a bundle settings and skills stop pointing into goes", func(t *testing.T) {
				t.Parallel()
				c := prunableCache(t)
				out, code := pruneRun(t, c)
				sees(t, out, code, 1, "pruned 5 cached")
				linked, skilled := bundleKeyCache(c.dir, "e"), bundleKeyCache(c.dir, "f")
				mustDo(t, os.WriteFile(c.settings, []byte(`{"hooks":{}}`), 0o600))
				mustDo(t, os.Remove(filepath.Join(c.skills, "fitness")))
				pruneDue(t, c.dir)
				out, code = pruneRun(t, c)
				sees(t, out, code, 1, "fitness: pruned 2 cached")
				gone(t, out, linked, skilled)
			})
			t.Run("a local Go check build in daily use stays", func(t *testing.T) {
				t.Parallel()
				c := prunableCache(t)
				repo := example(t, "happyRepo", goCheck(t, "go-rule", t.TempDir()))
				env := []string{"FITNESS_CACHE_DIR=" + c.dir, "FITNESS_CHECKS_DIR=" + c.handed}
				out, code := runDiscovery(t, c.engine, repo, env, "check", "go-rule")
				sees(t, out, code, 0, "fitness: building fitness/go-rule with go")
				builds, err := filepath.Glob(filepath.Join(c.dir, "checks", "*", "go-rule"))
				mustDo(t, err)
				if len(builds) != 1 {
					t.Fatalf("want one build of go-rule in the cache, got %v", builds)
				}
				mustDo(t, os.Chtimes(filepath.Dir(builds[0]), unusedCache, unusedCache))
				out, code = runDiscovery(t, c.engine, repo, env, "check", "go-rule")
				sees(t, out, code, 0, "All 1 checks passed")
				pruneDue(t, c.dir)
				out, code = runDiscovery(t, c.engine, repo, env, "check", "go-rule")
				sees(t, out, code, 0, "All 1 checks passed")
				absentText(t, out, "building fitness/go-rule")
				present(t, out, builds[0])
			})
			t.Run("folders an earlier prune set aside are settled", func(t *testing.T) {
				t.Parallel()
				c := prunableCache(t)
				taken := filepath.Join(c.dir, "checks", ".pruning-"+filepath.Base(handedCache(c)))
				mustDo(t, os.MkdirAll(taken, 0o700))
				free := filepath.Join(c.dir, "checks", "fitness-check-back-files-v1.0.0-"+platformCache+".tar")
				write(t, filepath.Join(c.dir, "checks", ".pruning-"+filepath.Base(free)), map[string]string{"fitness-check-back-files": "#!/bin/sh\n"})
				out, code := pruneRun(t, c)
				sees(t, out, code, 1, "md-files ran", "pruned 5 cached")
				gone(t, out, taken, filepath.Join(c.dir, "checks", ".pruning-"+filepath.Base(free)))
				present(t, out, handedCache(c), free)
			})
		}},
		{"a cache pruned an hour ago, and one more check release then went unused for 31 days", func(t *testing.T) {
			t.Parallel()
			c := prunableCache(t)
			out, code := pruneRun(t, c)
			sees(t, out, code, 1, "pruned 5 cached")
			release := filepath.Join(c.dir, "checks", "fitness-check-new-files-v1.0.0-"+platformCache+".tar")
			mustDo(t, os.Chtimes(release, unusedCache, unusedCache))
			out, code = pruneRun(t, c)
			sees(t, out, code, 1, "md-files ran")
			absentText(t, out, "pruned")
			present(t, out, release)

			// A day after the prune, a run prunes again, but only while GitHub
			// answers. Offline, a deleted check could not return.
			pruneDue(t, c.dir)
			indexAtCache(t, c.dir, time.Now().Add(-11*time.Minute))
			out, code = pruneRun(t, c, "HTTPS_PROXY="+silentListener(t), "NO_PROXY=", "no_proxy=", "GITHUB_API_URL=https://api.github.com")
			sees(t, out, code, 1, "md-files ran")
			absentText(t, out, "pruned")
			present(t, out, release)
			indexAtCache(t, c.dir, time.Now())
			out, code = pruneRun(t, c)
			sees(t, out, code, 1, "fitness: pruned 1 cached")
			gone(t, out, release)

			// A run that reads no index still prunes once GitHub answers its probe.
			other := prunableCache(t)
			indexAtCache(t, other.dir, time.Now().Add(-11*time.Minute))
			out, code = pruneRun(t, other)
			sees(t, out, code, 1, "fitness: pruned 5 cached")
		}},
		{"older engine and check versions beside newer cached ones", func(t *testing.T) {
			t.Parallel()
			t.Run("superseded versions go, with the unused sets linking them", func(t *testing.T) {
				t.Parallel()
				c := supersededCache(t)
				out, code := pruneRun(t, c.cacheCache)
				sees(t, out, code, 1, "md-files ran", "fitness: pruned 3 cached engine and check releases unused for 30 days or superseded")
				gone(t, out, c.pruned...)
				present(t, out, c.kept...)
			})
			t.Run("pinned, recently used and lately linked versions stay", func(t *testing.T) {
				t.Parallel()
				c := supersededCache(t)
				out, code := pruneRun(t, c.cacheCache)
				sees(t, out, code, 1, "pruned 3 cached")
				present(t, out, c.pinned, c.recent, c.live)

				// Once no set pins it exactly and a day passes unused, each goes too.
				mustDo(t, os.WriteFile(c.pinnedSet+".pins", []byte("pinned-files v1\n"), 0o600))
				mustDo(t, os.Chtimes(c.recent, twoDaysCache, twoDaysCache))
				pruneDue(t, c.dir)
				out, code = pruneRun(t, c.cacheCache)
				sees(t, out, code, 1, "fitness: pruned 3 cached")
				gone(t, out, c.pinned, c.recent, c.pinnedSet)
			})
			t.Run("the running engine and one asked for by version stay", func(t *testing.T) {
				t.Parallel()
				c := supersededCache(t)
				out, code := pruneRun(t, c.cacheCache)
				sees(t, out, code, 1, "md-files ran", "pruned 3 cached")
				present(t, out, c.running, c.engine)
				out, code = pruneRun(t, c.cacheCache)
				sees(t, out, code, 1, "md-files ran")

				env := fiPrivateCache(t)
				out, code = fiRun(t, t.TempDir(), env, "--install-only")
				sees(t, out, code, 0, "fitness: version=")
				bin := fiLastLine(out)
				key := filepath.Dir(bin)
				cache := filepath.Dir(key)
				newer := regexp.MustCompile(`^fitness-[0-9.]+-`).ReplaceAllString(filepath.Base(key), "fitness-99.0.0-")
				mustDo(t, os.MkdirAll(filepath.Join(cache, newer, "bundle-1"), 0o700))
				mustDo(t, os.Chtimes(key, twoDaysCache, twoDaysCache))
				indexAtCache(t, cache, time.Now())
				repo := example(t, "happyRepo", nil)
				out, _ = runDiscovery(t, c.engine, repo, []string{"FITNESS_CACHE_DIR=" + cache, "FITNESS_CHECKS_DIR=" + t.TempDir()}, "--policy=external", "--checks=md-files")
				absentText(t, out, "pruned")
				present(t, out, key)
			})
		}},
	}.run(t)
}

// describedAnew asserts a listed row names the summary now, from the
// program in the check's place, and no longer the summary before.
func describedAnew(t *testing.T, row, now, before string) {
	t.Helper()
	if !strings.Contains(row, now) || strings.Contains(row, before) {
		t.Errorf("the list must describe the check as the program now in its place does, %q:\n%s", now, row)
	}
}

func Test0002_8(t *testing.T) {
	cases{
		{"a repo pinning the bundle none has cached, whose first download GitHub answers 504 or 404: a 5xx is tried again, a 4xx fails at once, a CI run fails", func(t *testing.T) {
			t.Parallel()
			all := []string{"--policy=external", "--all", checksBundles}
			ci := []string{"CI=true", "GITHUB_ACTIONS=true"}
			for name, run := range map[string]struct {
				status, code, tries int
				env, args, want     []string
			}{
				// A bundle it cannot get leaves each check an info row, so locally only a TODO fails the run.
				"504":       {http.StatusGatewayTimeout, 1, 2, nil, all, []string{"todo.md: holds a TODO", "failed in a way that may pass, so it tries again in 2s"}},
				"404":       {http.StatusNotFound, 0, 1, nil, all, []string{"check todo-free could not be fetched, so it judged nothing", "HTTP 404"}},
				"404 in CI": {http.StatusNotFound, 1, 1, ci, all, []string{"HTTP 404", "this fails the run"}},
				// A hook a CI job runs still notes why and goes on.
				"404 in a CI hook": {http.StatusNotFound, 0, 1, append(ci, "FITNESS_INTERNAL_HOOK=pre-commit"), all, []string{"HTTP 404", "could not be fetched, so it judged nothing"}},
			} {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					dir, _ := buildBundles(t)
					b := serveIndexedBundle(t, dir)
					b.refused = run.status
					cache := t.TempDir()
					b.record(t, cache)
					env := append([]string{"FITNESS_CACHE_DIR=" + cache, "BUNDLE_PIDS=" + filepath.Join(t.TempDir(), "pids")}, run.env...)
					out, code := runDiscovery(t, bundleDiscovery(t), repoBundlePinned(t, pinnedBundle), env, run.args...)
					sees(t, out, code, run.code, run.want...)
					if got := b.requests(); got != run.tries {
						t.Errorf("after HTTP %d the bundle must be asked for %d times, got %d:\n%s", run.status, run.tries, got, out)
					}
				})
			}
		}},
	}.run(t)
}
