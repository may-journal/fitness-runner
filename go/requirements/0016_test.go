// cspell:ignore autorelease
package requirements

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func Test0016_1(t *testing.T) {
	cases{
		{"a push that merges a release PR", func(t *testing.T) {
			t.Parallel()
			tag := jobsCheckout(workflowRelease(t, "ci.yml"))["tag-release"]
			hasAll(t, "the tag job", tag, "startsWith(github.event.head_commit.message, '"+mergedRelease+"')",
				"googleapis/release-please-action@", "skip-github-pull-request: true", "timeout-minutes: 2\n")
			for _, slow := range []string{"needs:", "setup-go", "actions/checkout@", "go run"} {
				if strings.Contains(tag, slow) {
					t.Errorf("the tag job must start at the merge and set up no Go, but holds %q:\n%s", slow, tag)
				}
			}
		}},
		{"a release tagged 7 s after its merge, then one tagged 20 s after", func(t *testing.T) {
			t.Parallel()
			merged := time.Date(2026, 12, 16, 19, 20, 30, 0, time.FixedZone("", -6*3600))
			for seconds, warns := range map[int]bool{7: false, 20: true} {
				run := runFitnessCI(t, ciStep{file: "ci.yml", command: "record-tag-time", env: []string{
					"TAG=v1.2.3", "MERGED_AT=" + merged.Format(time.RFC3339), "TAGGED_AT=" + itoa(int(merged.Unix())+seconds),
				}})
				sees(t, run.out, run.code, 0)
				sees(t, run.summary, 0, 0, "### Tagged v1.2.3 "+itoa(seconds)+" s after the merge")
				if strings.Contains(run.out, "::warning::") != warns {
					t.Errorf("a tag %d s after the merge warns = %v, want %v:\n%s", seconds, !warns, warns, run.out)
				}
			}
		}},
	}.run(t)
}

func Test0016_2(t *testing.T) {
	cases{
		{"any other push to main", func(t *testing.T) {
			t.Parallel()
			please := jobsCheckout(workflowRelease(t, "ci.yml"))["release-please"]
			hasAll(t, "the release-please job", please, "needs: fitness\n", "!startsWith(github.event.head_commit.message, '"+mergedRelease+"')")
		}},
	}.run(t)
}

func Test0016_3(t *testing.T) {
	cases{
		{"a release PR built from main and its change, then the squash commit its merge tags", func(t *testing.T) {
			t.Parallel()
			pr, merge := treesRelease(t)
			built := runStepRelease(t, "distribution.yml", "bundle", "Name the tree the build is of", pr, nil)
			tagged := runStepRelease(t, "release.yml", "attest", "Name the tree the tag is of", merge, nil)
			if built.code != 0 || built.outputs == "" || built.outputs != tagged.outputs {
				t.Errorf("the tag must name the tree the release PR built, got %q and %q:\n%s", built.outputs, tagged.outputs, built.out)
			}
		}},
		{"a tag whose tree a passing release PR run kept beside expired and fork copies", func(t *testing.T) {
			t.Parallel()
			const find = "Find the release PR run that built this tree"
			lookup := "api repos/" + repoPR + "/actions/artifacts?name=fitness-release-abc123"
			run := runStepRelease(t, "release.yml", "attest", find, t.TempDir(), []response{{Match: []string{lookup}, Stdout: "run=42\n"}}, "TREE=abc123")
			sees(t, run.out, run.code, 0)
			if !run.rp.called("gh", lookup) || run.outputs != "run=42\n" {
				t.Errorf("the tag must look up the files kept for its tree, got gh calls %q and output %q", run.rp.calls("gh"), run.outputs)
			}
			kept := `{"artifacts":[` + keptRelease(40, false, 9, "release-please--branches--main") + `,` +
				keptRelease(41, true, 1, "release-please--branches--main") + `,` + keptRelease(43, false, 1, "feature") + `,` +
				keptRelease(42, false, 1, "release-please--branches--main") + `]}`
			if got := jqRelease(t, stepRelease(t, "release.yml", "attest", find), kept); got != "run=42\n" {
				t.Errorf("the lookup must name this repo's release PR run whose files have not expired, got %q", got)
			}
		}},
		{"the tag's release workflow, and the files it publishes", func(t *testing.T) {
			t.Parallel()
			release := workflowRelease(t, "release.yml")
			for _, build := range []string{"distribution.yml", "build-release-bundle", "goreleaser-bundles", "goreleaser-tools"} {
				if strings.Contains(release, build) {
					t.Errorf("the tag must publish the release PR's files without building, but its workflow holds %q", build)
				}
			}
			download := stepRelease(t, "release.yml", "attest", "Download the files the release PR built and tested")
			hasAll(t, "the download", download, "name: fitness-release-${{ steps.tree.outputs.sha }}", "run-id: ${{ steps.build.outputs.run }}", "path: out")
			signed := stepRelease(t, "release.yml", "release", "Download the files the attest job signed")
			hasAll(t, "the release job's download", signed, "name: fitness-release-${{ needs.attest.outputs.tree }}", "run-id: ${{ needs.attest.outputs.run }}", "path: out")
			publish, err := os.ReadFile("../../.goreleaser-publish.yml")
			mustDo(t, err)
			hasAll(t, "the publish config", string(publish), "builds:\n  - skip: true", "glob: 'out/fitness-{{ .Version }}-*.tar.gz'", "glob: 'out/fitness-install-{{ .Version }}-*'")
		}},
	}.run(t)
}

func Test0016_4(t *testing.T) {
	t.Run("0016.4.1 a release PR's CI, whose kept files wait on smoke and every shard", func(t *testing.T) {
		t.Parallel()
		jobs := jobsCheckout(workflowRelease(t, "distribution.yml"))
		hasAll(t, "the bundle job", jobs["bundle"], "SNAPSHOT: true\n", "RELEASE_PR: ${{ startsWith(github.head_ref, 'release-please--') }}")
		hasAll(t, "the keep job", jobs["keep"], "needs: [bundle, smoke, requirements]\n", "if: ${{ startsWith(github.head_ref, 'release-please--') }}",
			"name: fitness-release-${{ needs.bundle.outputs.tree }}")
	})
	t.Run("0016.4.1 a release PR's bundle build, and GitHub fails the release index read", func(t *testing.T) {
		t.Parallel()
		run := runFitnessCI(t, ciStep{file: "distribution.yml", command: "build-release-bundle", env: []string{"SNAPSHOT=true", "RELEASE_PR=true"},
			files: map[string]string{embeddedPlaceholder: `{"format": 0}`},
			saved: map[string][]response{
				"curl":       {{Match: []string{"fitness-check-index/index.json"}, Stderr: "curl: (22) The requested URL returned error: 504\n", Exit: 22}},
				"goreleaser": {{Match: []string{"release"}}},
			}})
		sees(t, run.out, run.code, 1, "Could not embed the release index, so the release PR build, which its tag publishes, stops")
		if run.rp.called("goreleaser") {
			t.Errorf("a release PR must not build without the release index, got %q", run.rp.calls("goreleaser"))
		}
	})
	t.Run("0016.4.2 main moves under an open release PR, one already holding main, and one GitHub cannot update", func(t *testing.T) {
		t.Parallel()
		list := response{Match: []string{"pr list --state open --label autorelease: pending"}, Stdout: `[{"number":23}]` + "\n"}
		update := "api -X PUT repos/" + repoPR + "/pulls/23/update-branch"
		for _, c := range []struct {
			answer response
			want   string
		}{
			{response{Match: []string{update}, Stdout: "{}\n"}, "::notice::Brought main into release PR #23"},
			{response{Match: []string{update}, Stderr: "gh: There are no new commits on the base branch. (HTTP 422)\n", Exit: 1}, "::notice::Release PR #23 already holds main."},
			{response{Match: []string{update}, Stderr: "gh: merge conflict between base and head (HTTP 422)\n", Exit: 1},
				"::warning::Could not bring main into release PR #23, so its tag will find no build of its tree: gh: merge conflict"},
		} {
			run := runFitnessCI(t, ciStep{file: "ci.yml", command: "update-release-branch", saved: map[string][]response{"gh": {list, c.answer}}})
			sees(t, run.out, run.code, 0, c.want)
			if !run.rp.called("gh", update) {
				t.Errorf("main must merge into the release PR, got gh calls %q", run.rp.calls("gh"))
			}
		}
	})
}

func Test0016_5(t *testing.T) {
	cases{
		{"a tag whose tree no passing release PR run kept", func(t *testing.T) {
			t.Parallel()
			const why = "Say why the tag publishes nothing"
			hasAll(t, "the explaining step", stepRelease(t, "release.yml", "attest", why), "if: ${{ failure() && steps.build.outputs.run == '' }}")
			lookup := stepRelease(t, "release.yml", "attest", "Find the release PR run that built this tree")
			for _, body := range []string{`{"artifacts":[]}`, `{"artifacts":[` + keptRelease(41, true, 1, "release-please--branches--main") + `]}`} {
				if got := jqRelease(t, lookup, body); got != "run=\n" {
					t.Errorf("with no kept files the lookup must name no run, got %q", got)
				}
			}
			run := runStepRelease(t, "release.yml", "attest", why, t.TempDir(), nil, "TREE=abc123")
			sees(t, run.out, run.code, 0, "::error::No passing release PR run kept files for tree abc123, so the tag publishes nothing.")
		}},
	}.run(t)
}

// keptRelease is one artifact as the artifacts API lists it. Its run is on
// branch of repository head, and this repo is 1.
func keptRelease(run int, expired bool, head int, branch string) string {
	return fmt.Sprintf(`{"expired":%t,"workflow_run":{"id":%d,"repository_id":1,"head_repository_id":%d,"head_branch":%q}}`, expired, run, head, branch)
}

// treesRelease is a release PR's merge ref and the squash commit its merge
// makes: two repos with the same files and different commits.
func treesRelease(t *testing.T) (pr, merge string) {
	t.Helper()
	files := map[string]string{"version.txt": "1.2.3\n", "README.md": "# app\n"}
	pr, merge = t.TempDir(), t.TempDir()
	commit(t, pr, files, "Merge 4f1c into 9a2b")
	commit(t, merge, files, mergedRelease+"1.2.3 (#23)")
	return pr, merge
}

func Test0016_6(t *testing.T) {
	cases{
		{"the tag's release workflow", func(t *testing.T) {
			t.Parallel()
			release := workflowRelease(t, "release.yml")
			if jobs := jobsCheckout(release); !signedFirstRelease(jobs) {
				t.Errorf("after the attest job signs, one release job must publish, verify and promote, got jobs %v", slices.Collect(maps.Keys(jobs)))
			}
			if slow := slices.IndexFunc([]string{"setup-go", "go run", "make ", "build-release-bundle"}, func(s string) bool { return strings.Contains(release, s) }); slow >= 0 {
				t.Errorf("the release job must set up no Go and build nothing, but holds step %d of the list", slow)
			}
			if !checksFirstRelease(release) {
				t.Errorf("the published files must be checked before the promotion, which a failed check stops")
			}
		}},
		{"published files that match the release PR's build, then a bundle that differs", func(t *testing.T) {
			t.Parallel()
			repo, assets := publishedRelease(t)
			out, code := releaseToolRun(t, repo, servedRelease(t, assets, nil), "verify-published")
			sees(t, out, code, 0, "2 published assets and their checksums match the release PR's build")
			assets["fitness-1.0.1-linux-arm64.tar.gz"] = "a bundle the release PR did not build\n"
			out, code = releaseToolRun(t, repo, servedRelease(t, assets, nil), "verify-published")
			sees(t, out, code, 1, "published fitness-1.0.1-linux-arm64.tar.gz hashes", "but the release PR built")
		}},
		{"a job whose steps GitHub has timed", func(t *testing.T) {
			t.Parallel()
			jobs := `{"jobs":[{"name":"other","steps":[{"name":"Elsewhere","started_at":"2026-12-16T20:00:00Z","completed_at":"2026-12-16T20:09:00Z"}]},` +
				`{"name":"release","steps":[{"name":"Publish tested assets with GoReleaser","started_at":"2026-12-16T20:00:04Z","completed_at":"2026-12-16T20:00:16Z"},` +
				`{"name":"Download the published files back and check their hashes","started_at":"2026-12-16T20:00:16Z","completed_at":"2026-12-16T20:00:19Z"},` +
				`{"name":"Record each step's time","started_at":"2026-12-16T20:00:30Z","completed_at":null}]}]}`
			run := runFitnessCI(t, ciStep{file: "release.yml", command: "record-step-times", env: []string{"GITHUB_RUN_ID=7", "GITHUB_RUN_ATTEMPT=2", "GITHUB_JOB=release"},
				saved: map[string][]response{"gh": {{Match: []string{"api repos/" + repoPR + "/actions/runs/7/attempts/2/jobs"}, Stdout: jobs + "\n"}}}})
			sees(t, run.out, run.code, 0)
			sees(t, run.summary, 0, 0, "| Publish tested assets with GoReleaser | 12 |", "| Download the published files back and check their hashes | 3 |", "| Total | 15 |")
			if strings.Contains(run.summary, "Elsewhere") || strings.Contains(run.summary, "Record each step's time") {
				t.Errorf("the summary must time only this job's finished steps:\n%s", run.summary)
			}
		}},
	}.run(t)
}

func Test0016_7(t *testing.T) {
	cases{
		{"a bundle GitHub first answers with HTTP 502, and an installer whose first download drops", func(t *testing.T) {
			t.Parallel()
			repo, assets := publishedRelease(t)
			flaky := map[string]func(http.ResponseWriter){
				"fitness-1.0.1-linux-arm64.tar.gz": func(w http.ResponseWriter) { w.WriteHeader(http.StatusBadGateway) },
				"fitness-install-1.0.1-linux-arm64": func(w http.ResponseWriter) {
					w.Header().Set("Content-Length", "1000")
					w.WriteHeader(http.StatusOK)
					fmt.Fprint(w, "cut short")
				},
			}
			out, code := releaseToolRun(t, repo, servedRelease(t, assets, flaky), "verify-published")
			sees(t, out, code, 0, "tries again", "2 published assets and their checksums match")
		}},
	}.run(t)
}

// signedFirstRelease reports whether the workflow's only jobs are the attest
// job and the release job that waits on it.
func signedFirstRelease(jobs map[string]string) bool {
	return len(jobs) == 3 && jobs["attest"] != "" && strings.Contains(jobs["release"], "needs: attest\n")
}

// checksFirstRelease reports whether the release checks the published files
// before it promotes them, with nothing between that runs after a failure.
func checksFirstRelease(release string) bool {
	verify, promote := strings.Index(release, "run: fitness-ci verify-published\n"), strings.Index(release, "run: fitness-ci promote-release\n")
	if verify < 0 || promote < verify {
		return false
	}
	between := release[verify:promote]
	return !strings.Contains(between, "if:") && !strings.Contains(between, "continue-on-error")
}

// publishedRelease is a repo whose out/release.json lists a bundle and an
// installer the release PR built, and those assets by name.
func publishedRelease(t *testing.T) (string, map[string]string) {
	t.Helper()
	assets := map[string]string{"fitness-1.0.1-linux-arm64.tar.gz": "bundle\n", "fitness-install-1.0.1-linux-arm64": "installer\n"}
	var listed []string
	for _, name := range slices.Sorted(maps.Keys(assets)) {
		listed = append(listed, fmt.Sprintf(`{"name":%q,"sha256":"%x"}`, name, sha256.Sum256([]byte(assets[name]))))
	}
	repo := releaseToolRepo(t, map[string]string{"out/release.json": `{"version":"1.0.1","assets":[` + strings.Join(listed, ",") + `]}`})
	return repo, maps.Clone(assets)
}

// servedRelease serves assets and the release PR's checksums as release
// v1.0.1 of repoPR, failing each flaky asset's first request with its handler.
func servedRelease(t *testing.T, assets map[string]string, flaky map[string]func(http.ResponseWriter)) []string {
	t.Helper()
	_, built := publishedRelease(t)
	var sums strings.Builder
	for _, name := range slices.Sorted(maps.Keys(built)) {
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte(built[name])), name)
	}
	served := maps.Clone(assets)
	served["checksums.txt"] = sums.String()
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/"+repoPR+"/releases/download/v1.0.1/")
		mu.Lock()
		fail := flaky[name]
		delete(flaky, name)
		mu.Unlock()
		body, ok := served[name]
		switch {
		case fail != nil:
			fail(w)
		case !ok:
			http.NotFound(w, r)
		default:
			fmt.Fprint(w, body)
		}
	}))
	t.Cleanup(srv.Close)
	attested := standIn(t, map[string][]response{"gh": {{Match: []string{"attestation verify", "--repo " + repoPR, "--cert-identity-regex " + tagSigned(repoPR), "--deny-self-hosted-runners"}}}})
	return append(attested.env, "GITHUB_SERVER_URL="+srv.URL, "GITHUB_REPOSITORY="+repoPR)
}

func Test0016_8(t *testing.T) {
	t.Run("0016.8.1 a repo pinning the bundle, whose download GitHub first answers with HTTP 502, then one it cannot serve", func(t *testing.T) {
		t.Parallel()
		dir, _ := buildBundles(t)
		repo := repoBundlePinned(t, pinnedBundle)
		prefetch := func(status int) (string, int) {
			b := serveIndexedBundle(t, dir)
			b.refused = status
			cache := t.TempDir()
			b.record(t, cache)
			return runPinnedBundle(t, repo, cache, filepath.Join(t.TempDir(), "pids"), "prefetch")
		}
		out, code := prefetch(http.StatusBadGateway)
		sees(t, out, code, 0, "tries again")
		if lines := bundleLinesRelease(out); len(lines) != 2 || !strings.Contains(lines[0], "tries again") || !installedInInstall.MatchString(lines[1]) {
			t.Errorf("installing the bundle must print one summary line, naming only the retried download:\n%s", out)
		}
		out, code = prefetch(http.StatusNotFound)
		sees(t, out, code, 1, "HTTP 404")
		absentText(t, out, "installed")
	})
	t.Run("0016.8.1 a repo pinning the bundle, whose download crawls once, then one that always crawls", func(t *testing.T) {
		t.Parallel()
		dir, _ := buildBundles(t)
		repo := repoBundlePinned(t, pinnedBundle)
		prefetch := func(crawls int) (string, int, []string) {
			b := serveIndexedBundle(t, dir)
			b.crawls = crawls
			cache := t.TempDir()
			b.record(t, cache)
			out, code := runPinnedBundle(t, repo, cache, filepath.Join(t.TempDir(), "pids"), "prefetch")
			return out, code, b.from
		}
		out, code, from := prefetch(1)
		sees(t, out, code, 0, "tries again", "installed")
		if len(from) != 2 || from[0] == from[1] {
			t.Errorf("a crawling download must be dropped once and read over a new connection, got requests from %q", from)
		}
		out, code, from = prefetch(99)
		sees(t, out, code, 1, "gave up after 4 tries", "under 100 KB/s for 5 seconds")
		if len(from) != 4 {
			t.Errorf("a download must stop after 4 tries, got %d", len(from))
		}
	})
	t.Run("0016.8.2 a requirement shard filling its cache", func(t *testing.T) {
		t.Parallel()
		jobs := jobsCheckout(workflowRelease(t, "distribution.yml"))
		hasAll(t, "the requirements job", jobs["requirements"], "run: bin/fitness-ci prefetch-candidate\n")
		for _, job := range []string{"bundle", "requirements"} {
			if strings.Contains(jobs[job], "fetch-depth") || strings.Contains(jobs[job], "run-verifier smoke") {
				t.Errorf("the %s job must check out shallow and run no smoke test:\n%s", job, jobs[job])
			}
		}
		dir := t.TempDir()
		writeTools(t, dir, map[string]string{"out/fitness-release-linux-amd64": tool("verifier"), "out/fitness-install-1.2.3-linux-amd64": tool("installer")})
		run := runFitnessCI(t, ciStep{file: "distribution.yml", command: "prefetch-candidate", dir: dir, env: []string{"VERIFIER=out/fitness-release-linux-amd64", "PLATFORM=linux-amd64"}})
		sees(t, run.out, run.code, 0, "verifier seed", "installer -- prefetch")
	})
	t.Run("0016.8.2 a requirement shard's cache, with GitHub silent on the index", func(t *testing.T) {
		t.Parallel()
		// A shard's empty cache, with GitHub silent on the index, still downloads the bundle.
		built, _ := buildBundles(t)
		b := serveIndexedBundle(t, built)
		repo := repoBundlePinned(t, pinnedBundle)
		out, code := silentRun(t, b.index(t, versionBundles), repo, []string{"FITNESS_CACHE_DIR=" + t.TempDir(), "CI=true", "GITHUB_ACTIONS=true"}, "prefetch")
		sees(t, out, code, 0, "so this run works offline against the index embedded in this release", "installed 3 checks in ")
		if got := b.downloaded(); got != 1 {
			t.Errorf("a shard's empty cache must download the bundle, got %d downloads:\n%s", got, out)
		}

		// A cache restored from a newer index keeps its bundle, and downloads nothing.
		first := t.TempDir()
		b.record(t, first)
		out, code = runPinnedBundle(t, repo, first, filepath.Join(t.TempDir(), "pids"), "prefetch")
		sees(t, out, code, 0, "installed 3 checks in ")
		restored := t.TempDir()
		mustDo(t, os.CopyFS(filepath.Join(restored, "checks"), os.DirFS(filepath.Join(first, "checks"))))
		before := b.downloaded()
		out, code = silentRun(t, b.index(t, "v1.2.2"), repo, []string{"FITNESS_CACHE_DIR=" + restored, "CI=true", "GITHUB_ACTIONS=true"}, "prefetch")
		sees(t, out, code, 0, "installed 3 checks in ")
		if got := b.downloaded() - before; got != 0 {
			t.Errorf("a restored bundle must download nothing, got %d downloads:\n%s", got, out)
		}
	})
	t.Run("0016.8.2 `fitness-install --with-checks` in a GitHub job, with a stale cached index and GitHub silent", func(t *testing.T) {
		t.Parallel()
		b, cache := bundledInstall(t)
		b.recordAt(t, cacheDir(cache), b.index(t, versionBundles), time.Now().Add(-time.Hour))
		out, code := fiRun(t, repoBundlePinned(t, pinnedBundle), slices.Concat(cache, silentEnv(t), fiAction(t.TempDir())), "--with-checks", "--install-only")
		sees(t, out, code, 0, "so this run works offline against the index cached", "installed 3 checks in ")
		if got := b.downloaded(); got != 1 {
			t.Errorf("a GitHub job must download the bundle, got %d downloads:\n%s", got, out)
		}
	})
	t.Run("0016.8.2 a run in a GitHub job, with GitHub silent on the index", func(t *testing.T) {
		t.Parallel()
		dir, _ := buildBundles(t)
		b := serveIndexedBundle(t, dir)
		out, code := silentRun(t, b.index(t, versionBundles), repoBundlePinned(t, pinnedBundle), []string{"FITNESS_CACHE_DIR=" + t.TempDir(), "CI=true", "GITHUB_ACTIONS=true"}, "--policy=external", "--all", checksBundles)
		sees(t, out, code, 1, "todo.md: holds a TODO")
		if got := b.downloaded(); got != 1 {
			t.Errorf("a run in a GitHub job must download the bundle, got %d downloads:\n%s", got, out)
		}
	})
	t.Run("0016.8.2 a pre-commit hook in a GitHub job, with GitHub silent on the index", func(t *testing.T) {
		t.Parallel()
		dir, _ := buildBundles(t)
		b := serveIndexedBundle(t, dir)
		env := []string{"FITNESS_CACHE_DIR=" + t.TempDir(), "CI=true", "GITHUB_ACTIONS=true", "FITNESS_INTERNAL_HOOK=pre-commit"}
		out, code := silentRun(t, b.index(t, versionBundles), repoBundlePinned(t, pinnedBundle), env, "--policy=external", "--all", checksBundles)
		sees(t, out, code, 0, "GitHub did not answer", "check todo-free could not be fetched, so it judged nothing")
		absentText(t, out, "todo.md: holds a TODO")
		if got := b.requests(); got != 0 {
			t.Errorf("a hook must skip the download when GitHub is silent, asked %d times:\n%s", got, out)
		}
	})
}

// silentRun runs fitness in repo with env added, behind a proxy that never
// answers. The release embeds index.
func silentRun(t *testing.T, index []byte, repo string, env []string, args ...string) (string, int) {
	t.Helper()
	return runDiscovery(t, bundleEmbedding(t, index), repo, append(silentEnv(t), env...), args...)
}

// silentEnv sends every HTTPS request through a proxy that never answers.
func silentEnv(t *testing.T) []string {
	t.Helper()
	return []string{"HTTPS_PROXY=" + silentListener(t), "NO_PROXY=", "no_proxy="}
}

// bundleLinesRelease is each line of out that names the bundle or the
// checks installed, leaving out the summary of the run.
func bundleLinesRelease(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "fitness-bundle-") || strings.Contains(line, " checks in ") {
			lines = append(lines, line)
		}
	}
	return lines
}
