package main

import (
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/comments"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/lang"
	"github.com/may-journal/fitness-runner/go/pkg/lang/langs"
	"github.com/may-journal/fitness-runner/go/pkg/walkfs"
)

// withViews builds both views of the scoped files, else of tracked's list,
// once for a run of several file checks. Its Remove deletes them too.
func withViews(root string, checks []resolved, env []string, tracked walkfs.Shared) (walkfs.Shared, []string) {
	if len(checks) < 2 || !slices.ContainsFunc(checks, readsFiles) {
		return tracked, env
	}
	return shareViews(root, orAll(scopedFiles(env), tracked.Paths)).onto(tracked, env)
}

// orAll is files, or all when the run judges every tracked file.
func orAll(files, all []string) []string {
	if files == nil {
		return all
	}
	return files
}

// shareViews writes both views of files for the run's checks.
func shareViews(root string, files []string) sharedPart {
	views := comments.ShareViews(root, files)
	return sharedPart{env: views.Env, remove: views.Remove}
}

// testScanWait bounds the shared test scan, which runs before any check
// starts. A slower scan shares nothing, and each check scans for itself.
const testScanWait = 2 * time.Second

// withTestScan scans the requirement tests once for a run of several checks
// that read them, and clears an inherited scan otherwise. Its Remove deletes the scan too.
func withTestScan(root string, checks []resolved, env []string, tracked walkfs.Shared) (walkfs.Shared, []string) {
	readers := slices.DeleteFunc(slices.Clone(checks), func(c resolved) bool { return !c.desc.Tests })
	if len(readers) < 2 {
		return tracked, append(env, lang.TestScanEnv+"=")
	}
	tracked.Remember(root)
	scan, remove := lang.ShareTestScan(root, langs.All, testScanWait)
	removeTracked := tracked.Remove
	tracked.Remove = func() {
		remove()
		removeTracked()
	}
	return tracked, append(env, scan...)
}

// readsFiles reports a check that judges the repo's files.
func readsFiles(c resolved) bool {
	return c.desc.Scope == checkkit.ScopeFiles
}

// scopedFiles lists the files env scopes the run to, or nil when the run
// judges every file. A scope is the changed files or a `--dir` folder's.
func scopedFiles(env []string) []string {
	for _, entry := range env {
		if changed, ok := strings.CutPrefix(entry, changedFilesEnv+"="); ok {
			return lines(changed)
		}
		if name, ok := strings.CutPrefix(entry, checkkit.ScopeFileEnv+"="); ok {
			data, err := os.ReadFile(name)
			if err == nil {
				return lines(string(data))
			}
		}
	}
	return nil
}

// lines splits text into its non-empty lines.
func lines(text string) []string {
	return slices.DeleteFunc(strings.Split(text, "\n"), func(s string) bool { return s == "" })
}

// withGitState asks git once what several checks would each ask, about the
// scoped files, else tracked's list. Its Remove deletes the answers too.
func withGitState(root string, checks []resolved, env []string, tracked walkfs.Shared) (walkfs.Shared, []string) {
	if len(checks) < 2 {
		return tracked, env
	}
	return shareGitState(root, tracked, orAll(scopedFiles(env), tracked.Paths)).onto(tracked, env)
}

// shareGitState shares, side by side, which of files are generated and the
// answers to gitx.SharedCalls.
func shareGitState(root string, tracked walkfs.Shared, files []string) sharedPart {
	var generated, answers sharedPart
	var wg sync.WaitGroup
	wg.Go(func() { generated.env, generated.remove = walkfs.ShareGenerated(root, tracked, files) })
	wg.Go(func() { answers.env, answers.remove = shareAnswers(root) })
	wg.Wait()
	return sharedPart{env: append(generated.env, answers.env...), remove: func() {
		generated.remove()
		answers.remove()
	}}
}

// shareAnswers writes git's answers to gitx.SharedCalls for every check to
// read, returning the env entry and what removes the file, or none.
func shareAnswers(root string) ([]string, func()) {
	raw, err := gitx.Repo(root).SharedAnswers()
	if err != nil {
		return nil, func() {}
	}
	file, err := walkfs.WriteShared("fitness-git-*", raw)
	if err != nil {
		return nil, func() {}
	}
	return []string{gitx.AnswersEnv + "=" + file}, func() { _ = os.Remove(file) }
}

// sharedPart is one piece of work the runner shares with its checks: the env
// entries naming it and what removes it.
type sharedPart struct {
	env    []string
	remove func()
}

// onto hands p's env entries to the run and chains p's removal onto tracked's.
func (p sharedPart) onto(tracked walkfs.Shared, env []string) (walkfs.Shared, []string) {
	removeTracked := tracked.Remove
	tracked.Remove = func() {
		p.remove()
		removeTracked()
	}
	return tracked, append(env, p.env...)
}
