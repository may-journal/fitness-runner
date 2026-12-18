package requirements

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// checksModule is the Go module of fitness-checks, whose check folders each
// hold a failing example at testdata/failing.txtar.
const checksModule = "github.com/may-journal/fitness-checks"

// checksRef is the fitness-checks commit whose failing examples 0018.3 runs.
const checksRef = "80521816bf66f280847147ccc8e3b294e310f9ca"

// exampleManifest is the file in a failing example that says how to run it,
// which the hook test leaves out of the repo.
const exampleManifest = ".fitness-example.json"

// failingExamples maps each installed check to its failing example, read
// from fitness-checks at checksRef through the Go module proxy.
func failingExamples(t *testing.T) map[string]string {
	t.Helper()
	cmd := exec.Command("go", "mod", "download", "-json", checksModule+"@"+checksRef)
	cmd.Dir, cmd.Env = t.TempDir(), append(os.Environ(), "GOFLAGS=", "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go mod download %s@%s: %v\n%s", checksModule, checksRef, err, out)
	}
	var module struct{ Dir string }
	mustDo(t, json.Unmarshal(out, &module))
	examples := map[string]string{}
	for _, name := range strings.Fields(catalogRows) {
		path := filepath.Join(module.Dir, "cmd", "fitness-check-"+name, "testdata", "failing.txtar")
		if _, err := os.Stat(path); err == nil {
			examples[name] = path
		}
	}
	return examples
}

// failingRepo stages the example's files but not its manifest on an empty
// first commit, as Claude's change. setUp says a manifest asks for setup a stop can't give.
func failingRepo(t *testing.T, path string) (repo string, setUp bool) {
	t.Helper()
	repo = t.TempDir()
	files := map[string]string{".fitnessrc.json": "{}\n"}
	maps.Copy(files, archiveFiles(t, path))
	_, setUp = files[exampleManifest]
	delete(files, exampleManifest)
	commit(t, repo, nil, "chore(repo): start the repo")
	write(t, repo, files)
	git(t, repo, "add", "-A")
	return repo, setUp
}

// archiveFiles reads the files of the txtar archive at path by name. ADR
// 0005 bars required modules, so it reads the format itself: each
// "-- name --" line starts a file that runs to the next.
func archiveFiles(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	mustDo(t, err)
	files, name := map[string]string{}, ""
	for _, line := range strings.SplitAfter(string(raw), "\n") {
		if marked, ok := fileMarker(line); ok {
			name, files[marked] = marked, ""
		} else if name != "" {
			files[name] += line
		}
	}
	return files
}

// fileMarker is the file name a txtar marker line starts, and whether line
// is one.
func fileMarker(line string) (string, bool) {
	inner, opens := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "-- ")
	name, closes := strings.CutSuffix(inner, " --")
	name = strings.TrimSpace(name)
	return name, opens && closes && name != ""
}

// blockReason is the reason the hook's JSON on out blocks with, or "" when
// it let the event pass.
func blockReason(t *testing.T, out string) string {
	t.Helper()
	var verdict struct{ Reason string }
	if strings.TrimSpace(out) == "" {
		return ""
	}
	mustDo(t, json.NewDecoder(strings.NewReader(out)).Decode(&verdict))
	return verdict.Reason
}

// blockTokens is about how many tokens reason costs, at four characters a
// token, as the hook log counts them.
func blockTokens(reason string) int {
	return (utf8.RuneCountInString(reason) + 3) / 4
}
