// cspell:ignore mvnw gradlew GOPRIVATE

package requirements

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/acceptance"
)

// standIns are the external programs tests replace with saved responses,
// including the tools and fitness commands the workflow steps run.
var standIns = []string{"gh", "eslint", "prettier", "biome", "vitest", "swiftlint", "java", "mvn", "mvnw", "gradle", "gradlew", "docker", "go", "goreleaser", "unzip", "curl", "fitness"}

// TestMain lets this test binary stand in for those programs. Run under one
// of their names, it answers from saved responses instead of running tests.
func TestMain(m *testing.M) {
	if name := filepath.Base(os.Args[0]); slices.Contains(standIns, name) {
		os.Exit(replay(name, os.Args[1:]))
	}
	if name := filepath.Base(os.Args[0]); strings.HasPrefix(name, timedPrefix) {
		os.Exit(timedCheck(name, os.Args[1:]))
	}
	acceptance.KeepHostGitOut()
	code := m.Run()
	removeFitnessCI()
	os.Exit(code)
}

// response is one saved answer: when every Match string appears in the call's
// arguments, the stand-in writes Files, prints Stdout and exits.
type response struct {
	Match  []string          `json:"match"`
	Files  map[string]string `json:"files"`
	Stdout string            `json:"stdout"`
	Stderr string            `json:"stderr"`
	Exit   int               `json:"exit"`
	// Wait, when set, is how many seconds the stand-in hangs first, as a
	// stalled service does.
	Wait int `json:"wait"`
	// Token, when set, also requires the call's GH_TOKEN to equal it.
	Token string `json:"token"`
	// Times, when set, answers only while at most that many logged calls
	// hold every Match string. Calls another response answered count too.
	Times int `json:"times"`
	// Kill, when set, kills the process that ran the stand-in, as a signal
	// stops a check midway.
	Kill bool `json:"kill"`
}

// replay answers one call from $FITNESS_REPLAY/<name>.json, the first
// response that matches, and logs the call to $FITNESS_REPLAY/<name>.log.
// A call that reads its input from stdin logs that input after its arguments.
func replay(name string, args []string) int {
	dir := os.Getenv("FITNESS_REPLAY")
	call := strings.Join(args, " ")
	if readsStdin(call) {
		sent, _ := io.ReadAll(os.Stdin)
		call += " " + string(sent)
	}
	logCall(filepath.Join(dir, name+".log"), loggedCall(name, call))
	var saved []response
	raw, _ := os.ReadFile(filepath.Join(dir, name+".json"))
	_ = json.Unmarshal(raw, &saved)
	for _, r := range saved {
		if r.answers(name, call) {
			return r.answer()
		}
	}
	if answer := derived(name, call, saved); answer != "" {
		fmt.Println(answer)
		return 0
	}
	fmt.Fprintf(os.Stderr, "%s stand-in: no saved response for: %s\n", name, call)
	return 97
}

// pagesRead matches the reads that look for a PR's pages, as artifacts and as
// comments.
var pagesRead = regexp.MustCompile(`^api --paginate repos/\S+/(pulls/\d+/artifacts\?per_page=100&commit_oid=all --jq .*|issues/\d+/comments\?per_page=100)$`)

// noPages answers such a read with an empty list.
func noPages(name, call string) string {
	if name == "gh" && pagesRead.MatchString(call) {
		return "[]"
	}
	return ""
}

// derived answers the gh reads that follow from what a test already saved:
// the event's pull request, and a pull request's branches.
func derived(name, call string, saved []response) string {
	if pr, ok := eventPR(name, call); ok {
		return pr
	}
	if read := branchesRead.FindStringSubmatch(call); name == "gh" && read != nil {
		return fmt.Sprintf(`{"base":%q,"default":"main"}`, savedBase(read[1], saved))
	}
	return noPages(name, call)
}

// answer acts out r: it waits, kills its caller when asked, writes r's
// files and output, and returns r's exit code.
func (r response) answer() int {
	time.Sleep(time.Duration(r.Wait) * time.Second)
	if r.Kill {
		_ = syscall.Kill(os.Getppid(), syscall.SIGKILL)
	}
	writeFiles(r.Files)
	fmt.Print(r.Stdout)
	fmt.Fprint(os.Stderr, r.Stderr)
	return r.Exit
}

// loggedCall is call, plus the GOPRIVATE a go call ran with, so tests see it.
func loggedCall(name, call string) string {
	if private := os.Getenv("GOPRIVATE"); name == "go" && private != "" {
		return call + " GOPRIVATE=" + private
	}
	return call
}

// readsStdin reports whether a call reads its input or body from stdin.
func readsStdin(call string) bool {
	return strings.Contains(call, "--input -") || strings.Contains(call, "--body-file -")
}

// eventPR answers a gh read of the event's pull request with the event's
// number, title and body unless a saved response overrides it.
func eventPR(name, call string) (string, bool) {
	pr := savedEventPR()
	if name != "gh" || pr == nil {
		return "", false
	}
	path := fmt.Sprintf("repos/%s/pulls/%d", os.Getenv("GITHUB_REPOSITORY"), pr.Number)
	if !strings.HasPrefix(call, "api ") || !strings.HasSuffix(call, " "+path) {
		return "", false
	}
	out, err := json.Marshal(pr)
	return string(out), err == nil
}

// branchesRead matches the read of the branch a pull request merges into and
// of its repo's default branch.
var branchesRead = regexp.MustCompile(`^api repos/\S+/pulls/(\d+) --jq \{base: \.base\.ref, default: \.base\.repo\.default_branch\}$`)

// savedBase is the base that a saved answer gives pull request number, else
// main.
func savedBase(number string, saved []response) string {
	for _, r := range saved {
		var pr struct {
			Number json.Number `json:"number"`
			Base   string      `json:"base"`
		}
		if json.Unmarshal([]byte(r.Stdout), &pr) == nil && pr.Number.String() == number && pr.Base != "" {
			return pr.Base
		}
	}
	return "main"
}

// eventPRFields are the pull request fields a gh read of one PR returns.
type eventPRFields struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// savedEventPR is the pull request the saved Actions event carries, or nil
// when there is no event or it carries none.
func savedEventPR() *eventPRFields {
	var ev struct {
		PR *eventPRFields `json:"pull_request"`
	}
	raw, err := os.ReadFile(os.Getenv("GITHUB_EVENT_PATH"))
	if err != nil || json.Unmarshal(raw, &ev) != nil {
		return nil
	}
	return ev.PR
}

// writeFiles writes each file a saved answer leaves behind, such as a test
// report, relative to the folder the stand-in runs in.
func writeFiles(files map[string]string) {
	for name, body := range files {
		_ = os.MkdirAll(filepath.Dir(name), 0o755)
		_ = os.WriteFile(name, []byte(body), 0o644)
	}
}

// answers reports whether r answers name's call. Every Match string appears
// in it, it runs with r's Token as GH_TOKEN when set, and r is fresh.
func (r response) answers(name, call string) bool {
	return matches(call, r.Match) && (r.Token == "" || os.Getenv("GH_TOKEN") == r.Token) && r.fresh(name)
}

// fresh reports whether r still answers name's calls. It has no Times, or
// it matched at most Times of the calls logged so far.
func (r response) fresh(name string) bool {
	return r.Times == 0 || replays{dir: os.Getenv("FITNESS_REPLAY")}.count(name, r.Match...) <= r.Times
}

// matches reports whether every want appears in call.
func matches(call string, want []string) bool {
	for _, w := range want {
		if !strings.Contains(call, w) {
			return false
		}
	}
	return true
}

// logCall appends one call, newline-separated, to path.
func logCall(path, call string) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, strings.ReplaceAll(call, "\n", `\n`))
}

// replays is a test's stand-ins: the environment putting them first on PATH and
// the folder holding their saved responses and call logs.
type replays struct {
	env []string
	dir string
}

// standIn puts a stand-in for each named program first on PATH, answering from
// saved responses, and returns the environment to run fitness with.
func standIn(t *testing.T, saved map[string][]response) replays {
	t.Helper()
	self, err := os.Executable()
	mustDo(t, err)
	dir, bin := t.TempDir(), t.TempDir()
	for name, responses := range saved {
		data, err := json.Marshal(responses)
		mustDo(t, err)
		mustDo(t, os.WriteFile(filepath.Join(dir, name+".json"), data, 0o644))
		mustDo(t, os.Symlink(self, filepath.Join(bin, name)))
	}
	path := bin + string(os.PathListSeparator) + os.Getenv("PATH")
	return replays{env: []string{"PATH=" + path, "FITNESS_REPLAY=" + dir}, dir: dir}
}

// calls returns every call the named stand-in received, in order.
func (r replays) calls(name string) []string {
	raw, _ := os.ReadFile(filepath.Join(r.dir, name+".log"))
	return strings.FieldsFunc(string(raw), func(c rune) bool { return c == '\n' })
}

// called reports whether some call to name holds every want.
func (r replays) called(name string, want ...string) bool {
	return r.count(name, want...) > 0
}

// count returns how many calls to name hold every want.
func (r replays) count(name string, want ...string) int {
	n := 0
	for _, c := range r.calls(name) {
		if matches(c, want) {
			n++
		}
	}
	return n
}
