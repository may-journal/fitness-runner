// Package check is the SDK for a repo's own fitness checks, written in Go.
// A repo writes its own rules as checks in a `fitness/` folder at its root.
// Fitness builds them, and runs them in the suite, the git hooks and CI,
// beside the installed checks. `fitness list` and `fitness explain` show
// them too.
//
// # Layout
//
// Each folder `fitness/<name>/` is one check, named in lowercase words
// joined by dashes. It needs no config.
//
//	fitness/
//	  go.mod          # once, for every Go check
//	  no-todo/
//	    README.md     # the rule, and how to pass it
//	    main.go       # the check, on this SDK
//	    main_test.go  # its unit tests
//	    config.json   # optional settings the check reads
//
// The README.md is required. Its first sentence is the check's summary in
// `fitness list`, and `fitness explain <name>` prints it. The main.go is a
// Go program built with `fitness/go.mod`. Folders named `internal` or
// `testdata`, or starting with `.` or `_`, hold shared code or fixtures, not
// checks.
//
// # Write a Go check
//
// Add `fitness/go.mod` once:
//
//	cd fitness
//	go mod init example.com/your-repo/fitness
//	go get github.com/may-journal/fitness-runner/go@main
//
// Write `fitness/no-todo/main.go`:
//
//	package main
//
//	import (
//		"strings"
//
//		"github.com/may-journal/fitness-runner/go/check"
//	)
//
//	// Rule fails each Swift source that holds a TODO.
//	var Rule = check.Check{Run: func(ctx *check.Context) (check.Result, error) {
//		files := ctx.InScope(ctx.Files(".swift"))
//		var found []check.Finding
//		for _, f := range files {
//			text, err := ctx.Read(f)
//			if err != nil {
//				return check.Result{}, err
//			}
//			if strings.Contains(text, "TODO") {
//				found = append(found, check.Finding{File: f, Rule: "no-todo", Message: "holds a TODO", Fix: "do it, or file an issue"})
//			}
//		}
//		return check.Found(len(files), found...), nil
//	}}
//
//	func main() { check.Main(Rule) }
//
// `fitness check no-todo` builds it into fitness's cache the first time,
// saying so on stderr, then runs only that check. Later runs reuse the build
// until the Go source, `go.mod`, `go.sum`, Go or fitness changes. A machine
// without Go fails the run, naming where to get Go. Main speaks the check
// protocol (go/pkg/checkkit) and reports a panic as info.
//
// # Unit-test a check
//
// Repo writes a fixture repo, and Judge runs the check on it. A test then
// proves the rule both ways:
//
//	func TestRule(t *testing.T) {
//		bad := check.Repo(t, map[string]string{"App.swift": "// TODO: ship\n"})
//		if got := check.Judge(t, Rule, bad); got.Ok {
//			t.Error("a TODO must fail")
//		}
//	}
//
// Test judges the repo the test runs in, as `fitness no-todo` does.
// `go -C fitness test ./...` runs every check's tests. A repo whose
// `requirements` check judges Go tests names each test for the acceptance it
// proves.
//
// # Share a check
//
// `fitness share` shows which checks every repo could use, and posts nothing.
// `fitness share no-todo` copies one into a clone of the shared checks and
// proves it there. It then asks before it pushes to your fork and opens a
// draft pull request. Fork the checks repo and merge its name first:
//
//	{"share": {"fork": "you/fitness-checks"}}
//
// Once every repo gets the check, org policy runs the shared one and names
// your folder to delete.
//
// # Rewrite a script in Go
//
// Shared checks are Go, so a script needs a rewrite first. Run `fitness share`
// with its name, which writes main.go and main_test.go beside the script. In
// main.go, list the files with Context.Files, read each with Context.Read, and
// return a Finding per problem. In main_test.go, give the check one repo that
// breaks the rule and one that keeps it.
//
// The `packages` setting in .fitnessrc.json lists the folders that hold their
// own requirement docs and tests. A check in Go needs a line there only when
// your repo has requirement docs, and `fitness share` then adds both:
//
//	{"packages": ["fitness/no-todo"]}
//
// Run `go -C fitness test ./no-todo` until it passes, then delete the script.
// `fitness share` now lists the check as ready.
//
// # Other executables
//
// Where Go is not wanted, an executable `check` file may stand in for
// main.go, such as a shell script. It speaks the check protocol itself. It
// runs with the repo root as its working folder and `--root <dir>` in its
// arguments, and prints one JSON result.
//
//	#!/bin/sh
//	[ "$1" = --describe ] && { echo '{"stage": "fast"}'; exit 0; }
//	n=$(git ls-files '*.swift' | grep -c .)
//	printf '{"ok":true,"errors":[],"filesChecked":%s}\n' "$n"
//
// The --describe line is optional. A script that answers no handshake runs
// once more for it, and again past two seconds. A slow script should
// answer it. Every run asks for it again, as the protocol says.
//
// # Names and requirement checks
//
// Name a check for the rule it holds. Its code and README say what the rule
// is, and a decision behind it stays in its issue.
//
// The line under the title is the summary `fitness list` shows. A README
// looks like this:
//
//	# no-scroll-work
//
//	Scrolling never waits on work.
//
//	## Check
//
//	<!-- What the check fails, and how to pass it. -->
//
// A `fitness/req-NNNN/` check may prove a requirement doc in place of tests,
// when its rule reads the repo itself. The requirements check then needs no
// test for its acceptances. A requirement check pairs with its doc like a
// test, and fails when it judged no files, since its scan is broken.
//
// # Where checks run
//
// The suite runs every local check after the installed ones, under org and
// external policy alike, in the same hooks and CI. A local check named like
// an installed one replaces it under external policy only, and org mode
// refuses it. `"localChecks": "<folder>"` in `.fitnessrc.json`
// names one more folder inside the repo, which may also hold flat
// `fitness-check-<name>` programs.
//
// A folder check that cannot run fails the run before any check starts.
// Causes include a missing README or program, a missing `fitness/go.mod`, or
// Go that does not build. A `localChecks` folder that is missing, empty or
// outside the repo fails it too. A program that is not executable, or is
// named like a `fitness` subcommand, fails it as well.
//
// In CI, the reusable workflow installs Go when `fitness/go.mod` exists. Blob
// mode (`--blob`) and the GitHub body checks, such as `pr-check`, use the
// same local and disabled checks.
package check

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/walkfs"
)

// Check is one check: what --describe says about it, and the function
// that judges a repo.
type Check struct {
	// Name is the check name. Empty takes the program's name, which is the
	// check's folder name when fitness builds it.
	Name string
	// Summary says in one line what the check enforces, for `fitness list`.
	// Empty takes the README's first sentence.
	Summary string
	// Tests puts the check in the test stage, beside the test runners,
	// when it runs a repo's test suite. Every other check is fast, and the
	// fast checks share one total instead of a limit each.
	Tests bool
	// MinFitness is the oldest fitness release, as major.minor.patch, that
	// runs the check as written. An older fitness stops the run and names
	// the upgrade.
	MinFitness string
	// Files is the pattern of the paths whose content the check reads, its
	// describe line's files field, and empty reads every file.
	Files string
	// Run judges the repo the context names. An error means the check could
	// not judge, which reports info and never fails a run.
	Run func(ctx *Context) (Result, error)
}

// Context is what a run gives a check.
type Context struct {
	// Root is the repo root, where the check runs.
	Root string
	// Args are the arguments after the check's name, as in `fitness
	// <name> --fix`.
	Args []string
	// Changed lists the files the run is scoped to, relative to Root; nil means
	// the run judges every file.
	Changed []string
	// Dir is the check's own folder relative to Root, such as
	// fitness/no-todo, or "" when the check runs outside fitness.
	Dir string
}

// DirEnv names the variable through which fitness hands a folder check
// its own folder, relative to the repo root.
const DirEnv = "FITNESS_CHECK_DIR"

// Main runs the check as its program, speaking the check protocol, and
// exits.
func Main(c Check) {
	checkkit.Main(c.kit())
}

// Shared is the check as a program of the shared checks runs it, which says
// that it reads the repo's files.
func (c Check) Shared() checkkit.Check {
	kit := c.kit()
	kit.Describe.Scope = checkkit.ScopeFiles
	return kit
}

// stage is the stage the check's describe line declares, empty for fast.
func (c Check) stage() string {
	if c.Tests {
		return checkkit.StageTests
	}
	return ""
}

// kit is the check as the shared protocol code runs it.
func (c Check) kit() checkkit.Check {
	name := c.Name
	if name == "" {
		name = strings.TrimPrefix(filepath.Base(os.Args[0]), checkkit.BinPrefix)
	}
	return checkkit.Check{
		Describe: checkkit.Describe{Name: name, Summary: c.Summary, Stage: c.stage(), MinFitness: c.MinFitness, Files: c.Files},
		Run: func(root string, args []string) (checkkit.Result, error) {
			return c.Run(&Context{Root: root, Args: args, Changed: checkkit.ChangedFiles(), Dir: os.Getenv(DirEnv)})
		},
	}
}

// Files lists the tracked files whose base name ends in any of exts, from the
// run's shared list; no exts lists every file.
func (ctx *Context) Files(exts ...string) []string {
	if len(exts) == 0 {
		exts = []string{""}
	}
	return walkfs.FilesByExt(ctx.Root, exts...)
}

// InScope narrows files to the ones the run is scoped to, keeping all of
// them when it judges every file.
func (ctx *Context) InScope(files []string) []string {
	if ctx.Changed == nil {
		return files
	}
	scoped := map[string]bool{}
	for _, f := range ctx.Changed {
		scoped[f] = true
	}
	var out []string
	for _, f := range files {
		if scoped[f] {
			out = append(out, f)
		}
	}
	return out
}

// Read returns the text of a file, given relative to Root.
func (ctx *Context) Read(rel string) (string, error) {
	data, err := os.ReadFile(filepath.Join(ctx.Root, filepath.FromSlash(rel)))
	return string(data), err
}

// Exists reports whether a file or folder, given relative to Root, exists.
func (ctx *Context) Exists(rel string) bool {
	_, err := os.Stat(filepath.Join(ctx.Root, filepath.FromSlash(rel)))
	return err == nil
}

// Config decodes the check's own config.json, in its folder, into v. A
// check without one leaves v as it is and returns false.
func (ctx *Context) Config(v any) (bool, error) {
	if ctx.Dir == "" {
		return false, nil
	}
	return decode(filepath.Join(ctx.Root, filepath.FromSlash(ctx.Dir), "config.json"), v)
}

// Settings decodes the repo's .fitnessrc.json, such as its policy, into
// v. A repo without one leaves v as it is and returns false.
func (ctx *Context) Settings(v any) (bool, error) {
	return ctx.ReadJSON(".fitnessrc.json", v)
}

// ReadJSON decodes a JSON file, given relative to Root, into v. A missing
// file leaves v as it is and returns false.
func (ctx *Context) ReadJSON(rel string, v any) (bool, error) {
	return decode(filepath.Join(ctx.Root, filepath.FromSlash(rel)), v)
}

// decode reads the JSON file at path into v, reporting whether it exists.
func decode(path string, v any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	return err == nil, err
}
