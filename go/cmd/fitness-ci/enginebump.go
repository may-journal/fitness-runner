package main

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/metadata"
	"github.com/may-journal/fitness-runner/go/pkg/actions"
)

// engineModule is the module an engine bump moves.
const engineModule = "github.com/may-journal/fitness-runner/go"

// engineBranch starts the name of every engine bump's branch.
const engineBranch = "deps/fitness-runner-"

// engineRequire matches a go.mod line naming engineModule at a version.
var engineRequire = regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(engineModule) + `\s+(v[0-9]\S*)`)

// engineBump is an engine bump PR as its gates read it.
type engineBump struct {
	pr   pullRequest
	view prView
	// modules are the go.mod and go.sum files the PR changes.
	modules []string
	// entry is whether the PR adds its one changelog entry.
	entry bool
}

func checkEngineBump(step actions.Step, _ []string) error {
	pr := stepPR()
	v, err := pr.view("author,headRefName,state,isDraft,headRefOid,baseRefOid")
	if err != nil {
		return err
	}
	b := &engineBump{pr: pr, view: v}
	return passThen(step, v.Head)(pr.passes(byAuthor(v), onEngineBranch(v), openAndReady(v), b.onlyEngineFiles, pr.onlyWrittenBy(metadata.AutomationBot()), b.movesOnlyEngine))
}

// onEngineBranch refuses a PR whose branch is not an engine bump's.
func onEngineBranch(v prView) gate {
	return func() (string, error) {
		if strings.HasPrefix(v.Branch, engineBranch) {
			return "", nil
		}
		return fmt.Sprintf("is on branch %s, not %s*, so a person approves it.", v.Branch, engineBranch), nil
	}
}

// onlyEngineFiles refuses a PR that changes no go.mod or go.sum. It also
// refuses any other file but one new changelog entry.
func (b *engineBump) onlyEngineFiles() (string, error) {
	files, err := b.pr.files()
	if err != nil {
		return "", err
	}
	var others []string
	for _, f := range files {
		others = append(others, b.keep(f)...)
	}
	switch {
	case len(others) > 0:
		return "changes more than go.mod, go.sum and a new changelog entry, so a person approves it: " + strings.Join(others, ", "), nil
	case len(b.modules) == 0:
		return "changes no go.mod or go.sum, so a person approves it.", nil
	}
	return "", nil
}

// keep adds a go.mod or go.sum f to the modules. It returns the names of any
// other f but the first new changelog entry, and both names of a rename.
func (b *engineBump) keep(f changedFile) []string {
	switch {
	case f.Previous != "":
		return []string{f.Previous, f.Filename}
	case moduleFile(f.Filename):
		b.modules = append(b.modules, f.Filename)
		return nil
	case changelogEntry(f) && !b.entry:
		b.entry = true
		return nil
	}
	return []string{f.Filename}
}

// moduleFile reports whether name is a go.mod or go.sum file.
func moduleFile(name string) bool {
	return slices.Contains([]string{"go.mod", "go.sum"}, path.Base(name))
}

// changelogEntry reports whether f adds an entry file to changelog/.
func changelogEntry(f changedFile) bool {
	return f.Status == "added" && path.Dir(f.Filename) == "changelog" && path.Ext(f.Filename) == ".md"
}

// movesOnlyEngine refuses a PR whose go.mod and go.sum files change more
// than engineModule by a patch or minor bump. It compares the head with the
// merge base, as the file list does.
func (b *engineBump) movesOnlyEngine() (string, error) {
	base, err := mergeBase(b.view)
	if err != nil {
		return "", err
	}
	problems, err := b.moduleProblems(base)
	if err != nil || len(problems) == 0 {
		return "", err
	}
	return "is not a patch or minor bump of " + engineModule + " alone, so a person approves it: " + strings.Join(problems, "; "), nil
}

// moduleProblems lists what the module files change from base beyond the
// engine's version, or that no go.mod moves it.
func (b *engineBump) moduleProblems(base string) ([]string, error) {
	var problems []string
	moved := false
	for _, file := range b.modules {
		found, ok, err := fileProblems(file, base, b.view.Head)
		if err != nil {
			return nil, err
		}
		problems, moved = append(problems, found...), moved || ok
	}
	return append(problems, when(!moved && len(problems) == 0, "no go.mod moves "+engineModule)...), nil
}

// fileProblems lists what the go.mod or go.sum file changes from base to
// head beyond the engine's version, and reports whether that version moves.
func fileProblems(file, base, head string) ([]string, bool, error) {
	from, err := fileAt(file, base)
	if err != nil {
		return nil, false, err
	}
	to, err := fileAt(file, head)
	if err != nil {
		return nil, false, err
	}
	if path.Base(file) == "go.sum" {
		return goSumProblems(file, from, to), false, nil
	}
	found, moved := goModProblems(file, from, to)
	return found, moved, nil
}

// goModProblems lists what file changes beyond engineModule's version, and
// reports whether that version moves.
func goModProblems(file, from, to string) ([]string, bool) {
	fromRest, fromVersion := withoutEngine(from)
	toRest, toVersion := withoutEngine(to)
	switch {
	case fromVersion == "" || toVersion == "":
		return []string{file + " does not require " + engineModule + " once before and after"}, false
	case fromRest != toRest:
		return []string{file + " changes more than the version of " + engineModule}, false
	case fromVersion == toVersion:
		return nil, false
	}
	return engineMove(engineModule+" in "+file, fromVersion, toVersion), true
}

// engineMove lists why from to to is no patch or minor bump to a release.
// A new major, a move back and a pre-release each count.
func engineMove(name, from, to string) []string {
	if !forward(from, to) {
		return []string{fmt.Sprintf("%s moves from %s to %s, not a patch or minor bump to a release", name, from, to)}
	}
	return bump(name, from, to)
}

// releaseVersion matches a tagged release such as v1.2.3, and no pre-release
// or pseudo-version.
var releaseVersion = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)$`)

// forward reports whether to is a tagged release after the release from.
func forward(from, to string) bool {
	f, t := releaseVersion.FindStringSubmatch(from), releaseVersion.FindStringSubmatch(to)
	if f == nil || t == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		a, _ := strconv.Atoi(f[i])
		b, _ := strconv.Atoi(t[i])
		if a != b {
			return b > a
		}
	}
	return false
}

// withoutEngine is text with engineModule's version left out, and that
// version, or "" when text names the module at a version other than once.
func withoutEngine(text string) (rest, version string) {
	found := engineRequire.FindAllStringSubmatchIndex(text, -1)
	if len(found) != 1 {
		return text, ""
	}
	at := found[0]
	return text[:at[2]] + text[at[3]:], text[at[2]:at[3]]
}

// goSumProblems lists the modules other than engineModule whose lines file
// adds or removes.
func goSumProblems(file, from, to string) []string {
	before, after := lineSet(from), lineSet(to)
	var problems []string
	for _, pair := range [][2]map[string]bool{{before, after}, {after, before}} {
		for line := range pair[0] {
			if module, _, _ := strings.Cut(line, " "); !pair[1][line] && module != engineModule {
				problems = append(problems, file+" changes "+module)
			}
		}
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}

// lineSet is text's non-blank lines.
func lineSet(text string) map[string]bool {
	set := map[string]bool{}
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			set[line] = true
		}
	}
	return set
}
