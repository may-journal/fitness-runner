package requirements

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func Test1391_1(t *testing.T) {
	cases{
		{"both source settings naming my org's repos", func(t *testing.T) {
			t.Parallel()
			srcInstalls(t, []string{"FITNESS_RELEASE_REPO=acme/fitness-engine", "FITNESS_CHECKS_REPO=acme/fitness-checks"}, "acme/fitness-engine", "acme/fitness-checks")
		}},
	}.run(t)
}

func Test1391_2(t *testing.T) {
	cases{
		{"neither source setting", func(t *testing.T) {
			t.Parallel()
			srcInstalls(t, []string{"FITNESS_RELEASE_REPO=", "FITNESS_CHECKS_REPO="}, "may-journal/fitness-runner", "may-journal/fitness-checks")
		}},
	}.run(t)
}

func Test1391_3(t *testing.T) {
	cases{
		{"a source set to a value that is not owner/name", func(t *testing.T) {
			t.Parallel()
			for _, name := range []string{"FITNESS_RELEASE_REPO", "FITNESS_CHECKS_REPO"} {
				for _, value := range []string{"https://example.com/acme", "acme/.."} {
					api := srcServer(t, http.NotFound)
					out, code := fiRun(t, t.TempDir(), slices.Concat(api.env, []string{name + "=" + value}), "--version", "latest", "--install-only")
					sees(t, out, code, 1, fmt.Sprintf("%s=%q is not a GitHub repo; set it as owner/name", name, value))
					if got := api.asked(); len(got) != 0 {
						t.Errorf("an install with %s=%s asked GitHub for %q, want nothing", name, value, got)
					}
				}
			}
		}},
	}.run(t)
}

func Test1391_4(t *testing.T) {
	cases{
		{"a cache holding today's latest release", func(t *testing.T) {
			t.Parallel()
			version := rlCandidate(t)
			cache := fiPrivateCache(t)
			api := srcServer(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintf(w, `{"tag_name":"v%s"}`, version) })
			for _, repo := range []string{"may-journal/fitness-runner", "acme/fitness-engine"} {
				out, code := fiRun(t, t.TempDir(), slices.Concat(cache, api.env, []string{"FITNESS_RELEASE_REPO=" + repo}), "--version", "latest", "--install-only")
				sees(t, out, code, 0, "fitness: version="+version+" ")
			}
			want := []string{"/repos/may-journal/fitness-runner/releases/latest", "/repos/acme/fitness-engine/releases/latest"}
			if got := api.asked(); !slices.Equal(got, want) {
				t.Errorf("two installs sharing a cache asked GitHub for %q, want %q", got, want)
			}
		}},
	}.run(t)
}

// srcInstalls installs the latest engine, then runs it on a repo pinning
// the checks bundle with an empty cache, all with env. It fails unless the
// release lookup asked only releases and the index read asked only checks.
func srcInstalls(t *testing.T, env []string, releases, checks string) {
	t.Helper()
	version := rlCandidate(t)
	api := srcServer(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintf(w, `{"tag_name":"v%s"}`, version) })
	out, code := fiRun(t, t.TempDir(), slices.Concat(fiPrivateCache(t), api.env, env), "--version", "latest", "--install-only")
	sees(t, out, code, 0, "fitness: version="+version+" ")
	api.wantOnly(t, "/repos/"+releases+"/releases/latest")

	dir, _ := buildBundles(t)
	index := serveIndexedBundle(t, dir).index(t, versionBundles)
	github := srcServer(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, srcIndexPath) {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(index)
	})
	env = append(env, "FITNESS_CACHE_DIR="+t.TempDir())
	out, code = runDiscovery(t, srcChecksHost(t, github.url), repoBundlePinned(t, pinnedBundle), env, "--policy=external", "--all", checksBundles)
	sees(t, out, code, 1, "downloaded bundle "+versionBundles+" with 3 checks", "todo.md: holds a TODO")
	github.wantOnly(t, "/"+checks+srcIndexPath)
}

// srcIndexPath ends the path of a checks repo's release index.
const srcIndexPath = "/releases/download/fitness-check-index/index.json"

// srcRecorder stands in for GitHub, keeping the path of every request.
type srcRecorder struct {
	url   string
	env   []string
	mu    sync.Mutex
	paths []string
}

// srcServer starts a srcRecorder answering with handle. Its env points the
// releases API at it, with no token.
func srcServer(t *testing.T, handle http.HandlerFunc) *srcRecorder {
	t.Helper()
	s := &srcRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.paths = append(s.paths, r.URL.Path)
		s.mu.Unlock()
		handle(w, r)
	}))
	t.Cleanup(srv.Close)
	s.url, s.env = srv.URL, []string{"GITHUB_API_URL=" + srv.URL, "GH_TOKEN=", "GITHUB_TOKEN="}
	return s
}

// asked is the path of every request so far, in order.
func (s *srcRecorder) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.paths)
}

// wantOnly fails unless some request came and every one asked for path.
func (s *srcRecorder) wantOnly(t *testing.T, path string) {
	t.Helper()
	got := s.asked()
	if len(got) == 0 || slices.ContainsFunc(got, func(p string) bool { return p != path }) {
		t.Errorf("asked GitHub for %q, want only %s", got, path)
	}
}

// srcHostLine is the source line naming the host of the checks releases.
const srcHostLine = `return "https://github.com/" + conf.ChecksRepo() + "/releases"`

// srcChecksHost builds the engine from source with host in place of
// github.com for the checks releases, and returns its folder. The repo
// path stays what the setting names.
func srcChecksHost(t *testing.T, host string) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("..", "internal", "distribution", "checks.go"))
	mustDo(t, err)
	if strings.Count(string(source), srcHostLine) != 1 {
		t.Fatalf("checks.go must hold this line once, for the test to replace: %s", srcHostLine)
	}
	pointed := strings.Replace(string(source), srcHostLine, `return "`+host+`/" + conf.ChecksRepo() + "/releases"`, 1)
	return builtReplacing(t, "fitness", map[string][]byte{"checks.go": []byte(pointed)})
}

func Test1391_5(t *testing.T) {
	cases{
		{"my org's bot named in `FITNESS_AUTOMATION_BOT`", func(t *testing.T) {
			t.Parallel()
			for _, named := range []string{"acme-automation[bot]", "acme-automation", "app/acme-automation"} {
				out, code, rp := judgeComment(t, eventComment(sloppy, "acme-automation[bot]", "Bot"), commentGitHub(""), "FITNESS_AUTOMATION_BOT="+named, "FITNESS_COMMENT_IGNORE_AUTHORS=")
				sees(t, out, code, 0, "Skipped "+commentURL, "0 targets checked")
				if len(rp.calls("gh")) > 0 {
					t.Errorf("want nothing read or written for the bot named %s, got gh calls %q", named, rp.calls("gh"))
				}
			}
			out, code, rp := judgeComment(t, eventComment(sloppy, "may-journal-automation[bot]", "Bot"), commentGitHub(""), "FITNESS_AUTOMATION_BOT=acme-automation[bot]", "FITNESS_COMMENT_IGNORE_AUTHORS=")
			sees(t, out, code, 1, sloppyError)
			if !rp.called("gh", "-X POST", "issues/9/comments") {
				t.Errorf("want today's bot judged and replied to once another bot is named, got gh calls %q", rp.calls("gh"))
			}
		}},
	}.run(t)
}
