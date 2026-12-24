// cspell:ignore Typeflag

package requirements

import (
	"archive/tar"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// versionBundles is the version every test bundle builds as.
const versionBundles = "v1.2.3"

// repoBundles is the releases repo the test bundle comes from.
const repoBundles = "acme/checks"

// tokenBundles is the token the fake releases API requires.
const tokenBundles = "test-token"

// checksBundles is the --checks flag that runs every check of the fixture.
const checksBundles = "--checks=todo-free,go-count,crashes"

// platformBundles is this machine's platform as bundle assets name it.
var platformBundles = runtime.GOOS + "-" + runtime.GOARCH

// otherBundles is a platform this machine is not, which the build makes too.
var otherBundles = cmp.Or(map[string]string{"linux-amd64": "darwin-arm64"}[platformBundles], "linux-amd64")

// builtBundles holds the one build of the fixture module the tests share.
var builtBundles struct {
	once sync.Once
	dir  string
	out  string
	err  error
}

// buildBundles builds the fixture module in testdata/bundle into a shared
// folder, once, for this platform and one other, with `fitness bundle`.
func buildBundles(t *testing.T) (dir, out string) {
	t.Helper()
	engine := filepath.Join(installOnly(t), "fitness")
	builtBundles.once.Do(func() {
		module, err := filepath.Abs(filepath.Join("testdata", "bundle"))
		if err != nil {
			builtBundles.err = err
			return
		}
		builtBundles.dir, err = os.MkdirTemp("", "bundles-")
		if err != nil {
			builtBundles.err = err
			return
		}
		cmd := exec.Command(engine, "bundle", "--module", module, "--version", versionBundles, "--out", builtBundles.dir, "--platform", platformBundles, "--platform", otherBundles)
		raw, err := cmd.CombinedOutput()
		builtBundles.out, builtBundles.err = string(raw), err
	})
	if builtBundles.err != nil {
		t.Fatalf("fitness bundle: %v\n%s", builtBundles.err, builtBundles.out)
	}
	return builtBundles.dir, builtBundles.out
}

// archiveBundles reads the files of the bundle archive for platform.
func archiveBundles(t *testing.T, dir, platform string) map[string][]byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "fitness-bundle-"+versionBundles+"-"+platform+".tar"))
	mustDo(t, err)
	files := map[string][]byte{}
	r := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := r.Next()
		if err == io.EOF {
			return files
		}
		mustDo(t, err)
		body, err := io.ReadAll(r)
		mustDo(t, err)
		if h.Typeflag == tar.TypeReg {
			files[h.Name] = body
		}
	}
}

// programBundles writes this platform's bundle program into a fresh folder
// and returns its path. It lets no test fork meanwhile, since a fork that holds
// the open file keeps the program from starting.
func programBundles(t *testing.T, dir string) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "fitness-bundle")
	body := archiveBundles(t, dir, platformBundles)["fitness-bundle"]
	syscall.ForkLock.RLock()
	err := os.WriteFile(program, body, 0o755)
	syscall.ForkLock.RUnlock()
	mustDo(t, err)
	return program
}

// releasesBundles is a fake GitHub releases API serving the bundle, which
// answers only requests that carry tokenBundles.
type releasesBundles struct {
	url       string
	mu        sync.Mutex
	downloads int
	unsigned  int
}

// serveBundles serves the built bundle of dir as release
// fitness-bundle-v1.2.3 of repoBundles. tampered serves a SHA-256 the
// archive does not match.
func serveBundles(t *testing.T, dir string, tampered bool) *releasesBundles {
	t.Helper()
	r := &releasesBundles{}
	asset := "fitness-bundle-" + versionBundles + "-" + platformBundles + ".tar"
	archive, err := os.ReadFile(filepath.Join(dir, asset))
	mustDo(t, err)
	sum := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), asset)
	if tampered {
		sum = fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("other")), asset)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer "+tokenBundles {
			r.mu.Lock()
			r.unsigned++
			r.mu.Unlock()
			http.NotFound(w, req)
			return
		}
		switch req.URL.Path {
		case "/repos/" + repoBundles + "/releases/tags/fitness-bundle-" + versionBundles:
			_ = json.NewEncoder(w).Encode(map[string]any{"assets": []map[string]string{
				{"name": asset, "url": r.url + "/assets/archive"},
				{"name": asset + ".sha256", "url": r.url + "/assets/sum"},
			}})
		case "/assets/archive":
			r.mu.Lock()
			r.downloads++
			r.mu.Unlock()
			_, _ = w.Write(archive)
		case "/assets/sum":
			_, _ = io.WriteString(w, sum)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	r.url = srv.URL
	return r
}

// repoBundlesNamed is a repo naming the bundle. Its files reach each fixture
// check, and its Markdown file holds a TODO.
func repoBundlesNamed(t *testing.T) string {
	t.Helper()
	config := `{"checkVersions": {"todo-free": "v1"}, "bundles": [{"repo": "` + repoBundles + `", "version": "` + versionBundles + `"}]}`
	repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": config})
	write(t, repo, map[string]string{"todo.md": "# Notes\n\nTODO: ship\n", "notes.txt": "plain\n", "tool/main.go": "package main\n\nfunc main() {}\n"})
	git(t, repo, "add", "-A")
	return repo
}

// envBundles is the environment of a run against r, with a private cache
// and a file each check notes its process in.
func envBundles(r *releasesBundles, cache, pids string, extra ...string) []string {
	return append([]string{"GITHUB_API_URL=" + r.url, "GH_TOKEN=" + tokenBundles, "FITNESS_CACHE_DIR=" + cache, "BUNDLE_PIDS=" + pids}, extra...)
}

// runBundles runs the installed fitness on repo with env and args.
func runBundles(t *testing.T, repo string, env []string, args ...string) (string, int) {
	t.Helper()
	return runDiscovery(t, bundleDiscovery(t), repo, env, append([]string{"--policy=external", "--all"}, args...)...)
}

// oneProcessBundles fails unless the two checks that note their process in
// file ran in one.
func oneProcessBundles(t *testing.T, file, out string) {
	t.Helper()
	data, err := os.ReadFile(file)
	mustDo(t, err)
	if got := strings.Fields(string(data)); len(got) != 2 || got[0] != got[1] {
		t.Errorf("both checks must run in one process, got process ids %q:\n%s", got, out)
	}
}

// downloadedOnce fails unless r served the bundle once, and only with the
// token.
func (r *releasesBundles) downloadedOnce(t *testing.T) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.downloads != 1 || r.unsigned != 0 {
		t.Errorf("two runs must download the bundle once, with the token, got %d downloads and %d requests without it", r.downloads, r.unsigned)
	}
}

// cellsBundles matches a row's status and file count.
var cellsBundles = regexp.MustCompile(`│ (passed|failed|info|skipped)\s+│ (\S+)\s+│`)

// verdictBundles is check's status and file count in out, without its time.
func verdictBundles(out, check string) string {
	m := cellsBundles.FindStringSubmatch(row(out, check))
	if m == nil {
		return ""
	}
	return m[1] + " " + m[2]
}

// sameVerdictBundles fails unless check gave the same verdict in the
// bundle's process, in bundled, as alone.
func sameVerdictBundles(t *testing.T, check, bundled, alone string) {
	t.Helper()
	if got, want := verdictBundles(bundled, check), verdictBundles(alone, check); got == "" || got != want {
		t.Errorf("%s in the bundle's process gave %q, alone %q:\n%s\n%s", check, got, want, bundled, alone)
	}
}

// indexedBundles fails unless the archive for platform holds the program
// and the index of the fixture's three checks.
func indexedBundles(t *testing.T, dir, platform string) {
	t.Helper()
	files := archiveBundles(t, dir, platform)
	if names := slices.Sorted(maps.Keys(files)); !slices.Equal(names, []string{"fitness-bundle", "index.json"}) {
		t.Errorf("the %s archive must hold the program and its index alone, got %q", platform, names)
	}
	var index struct {
		Format  int    `json:"format"`
		Version string `json:"version"`
		Checks  []struct {
			Name, Files, Stage string
		} `json:"checks"`
	}
	mustDo(t, json.Unmarshal(files["index.json"], &index))
	got := fmt.Sprint(index.Format, " ", index.Version, " ", index.Checks)
	if want := "1 v1.2.3 [{crashes \\.txt$ } {go-count \\.go$ tests} {todo-free \\.md$ }]"; got != want {
		t.Errorf("the %s index = %s, want %s", platform, got, want)
	}
}

// indexedBundle is a fake fitness-checks release serving the built
// bundle's archive at the URL the release index lists. It counts each
// request and download.
type indexedBundle struct {
	url       string
	sum       string
	mu        sync.Mutex
	tries     int
	downloads int
	// refused is the status the first request gets, or 0 for none.
	refused int
	// crawls is how many requests get the bundle at 10 KB/s.
	crawls int
	// from holds the address each request came from.
	from []string
	// tampered serves bytes the index's SHA-256 does not match.
	tampered bool
}

// serveIndexedBundle serves this platform's built bundle of dir as the
// checks bundle the release index lists.
func serveIndexedBundle(t *testing.T, dir string) *indexedBundle {
	t.Helper()
	archive, err := os.ReadFile(filepath.Join(dir, "fitness-bundle-"+versionBundles+"-"+platformBundles+".tar"))
	mustDo(t, err)
	b := &indexedBundle{sum: fmt.Sprintf("%x", sha256.Sum256(archive))}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/bundle.tar" {
			http.NotFound(w, req)
			return
		}
		if b.crawling(req.RemoteAddr) {
			crawl(w, req, string(archive))
			return
		}
		if status := b.answer(); status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		if b.tampered {
			_, _ = w.Write(append(slices.Clone(archive), 0))
			return
		}
		_, _ = w.Write(archive)
	}))
	t.Cleanup(srv.Close)
	b.url = srv.URL
	return b
}

// crawling records a request from the address from, and reports whether its
// answer crawls.
func (b *indexedBundle) crawling(from string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.from = append(b.from, from)
	return len(b.from) <= b.crawls
}

// answer counts a request. The first gets the refused status, if any; any
// other is 200 and counted as a download.
func (b *indexedBundle) answer() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tries++
	if b.refused != 0 && b.tries == 1 {
		return b.refused
	}
	b.downloads++
	return http.StatusOK
}

// record writes a fresh release index into cache, as GitHub would serve
// it. It lists the fixture's checks, and b as the bundle of major 1.
func (b *indexedBundle) record(t *testing.T, cache string) {
	t.Helper()
	b.recordAt(t, cache, b.index(t, versionBundles), time.Now())
}

// recordAt writes index into cache as the release index read at checked.
func (b *indexedBundle) recordAt(t *testing.T, cache string, index json.RawMessage, checked time.Time) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"value": index, "checked": checked.Format(time.RFC3339)})
	mustDo(t, err)
	mustDo(t, os.MkdirAll(cache, 0o700))
	mustDo(t, os.WriteFile(filepath.Join(cache, "check-index.json"), data, 0o600))
}

// index is a release index listing the fixture's checks, and b's archive
// as the bundle of major 1 at version.
func (b *indexedBundle) index(t *testing.T, version string) json.RawMessage {
	t.Helper()
	number := strings.TrimPrefix(version, "v")
	checks := map[string]any{}
	held := map[string]string{}
	for _, name := range []string{"todo-free", "go-count", "crashes"} {
		checks[name] = map[string]any{"majors": map[string]string{"1": "1.0.0"}, "versions": map[string]any{}}
		held[name] = "1.0.0"
	}
	bundle := map[string]any{"latest": number, "majors": map[string]string{"1": number}, "versions": map[string]any{number: map[string]any{
		"tag": "fitness-bundle-" + version, "checks": held,
		"artifacts": map[string]any{platformBundles: map[string]any{"url": b.url + "/bundle.tar", "sha256": b.sum}},
	}}}
	data, err := json.Marshal(map[string]any{"format": 1, "checks": checks, "bundle": bundle})
	mustDo(t, err)
	return data
}

// downloaded is how many times b served the bundle.
func (b *indexedBundle) downloaded() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.downloads
}

// requests is how many times the bundle was asked for.
func (b *indexedBundle) requests() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.tries
}

// cachedBundle is a repo pinning the bundle, and a cache a prefetch filled
// with that bundle and a fresh index.
func cachedBundle(t *testing.T) (b *indexedBundle, repo, cache string) {
	t.Helper()
	dir, _ := buildBundles(t)
	b, repo, cache = serveIndexedBundle(t, dir), repoBundlePinned(t, pinnedBundle), t.TempDir()
	b.record(t, cache)
	out, code := runPinnedBundle(t, repo, cache, filepath.Join(t.TempDir(), "pids"), "prefetch")
	sees(t, out, code, 0, "installed 3 checks in ")
	return b, repo, cache
}

// indexEnding is what a server does after sending half the release index.
type indexEnding int

const (
	// stalls sends nothing more and keeps the connection open.
	stalls indexEnding = iota
	// drops closes the connection.
	drops
)

// wholeIndexes serves each body whole, one per read in order, and returns
// the URL.
func wholeIndexes(t *testing.T, bodies ...string) string {
	t.Helper()
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		read := int(reads.Add(1)) - 1
		if read >= len(bodies) {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write([]byte(bodies[read]))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// cutIndex serves the first half of index, then the given ending. It
// returns the URL, and a count of the reads so far.
func cutIndex(t *testing.T, index []byte, ending indexEnding) (url string, asked func() int) {
	t.Helper()
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		reads.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(len(index)))
		_, _ = w.Write(index[:len(index)/2])
		_ = http.NewResponseController(w).Flush()
		if ending == drops {
			panic(http.ErrAbortHandler)
		}
		<-req.Context().Done()
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() int { return int(reads.Load()) }
}

// repoBundlePinned is a repo pinning the bundle with config. Its files reach
// each fixture check, and its Markdown file holds a TODO.
func repoBundlePinned(t *testing.T, config string) string {
	t.Helper()
	repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": config})
	write(t, repo, map[string]string{"todo.md": "# Notes\n\nTODO: ship\n", "notes.txt": "plain\n", "tool/main.go": "package main\n\nfunc main() {}\n"})
	git(t, repo, "add", "-A")
	return repo
}

// runPinnedBundle runs the installed fitness on repo with cache, as a clean
// machine with no checks handed down. Each check notes its process in pids.
func runPinnedBundle(t *testing.T, repo, cache, pids string, args ...string) (string, int) {
	t.Helper()
	return runDiscovery(t, bundleDiscovery(t), repo, []string{"FITNESS_CACHE_DIR=" + cache, "BUNDLE_PIDS=" + pids}, args...)
}
