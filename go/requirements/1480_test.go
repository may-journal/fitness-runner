package requirements

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The repos a share test moves a check between.
const (
	shareSource = "acme/secret-app"
	shareFork   = "ann/fitness-checks"
	shareChecks = "may-journal/fitness-checks"
)

// sharable is a repo ready to share its own check. Local repos stand in for
// the checks repo and the author's fork.
type sharable struct {
	repo, fork string
	env        []string
	gh         replays
}

// from makes the private source repo another one, named slug.
func (s sharable) from(t *testing.T, slug string) sharable {
	t.Helper()
	git(t, s.repo, "remote", "set-url", "origin", "https://github.com/"+slug+".git")
	answers := filepath.Join(s.gh.dir, "gh.json")
	raw, err := os.ReadFile(answers)
	mustDo(t, err)
	mustDo(t, os.WriteFile(answers, []byte(strings.ReplaceAll(string(raw), shareSource, slug)), 0o644))
	return s
}

// share is a sharable whose repo holds files and is private. The config on
// GitHub is config, and GitHub answers for the fork with fork.
func share(t *testing.T, files map[string]string, config, fork string) sharable {
	t.Helper()
	s := sharable{repo: example(t, "happyRepo", files), fork: t.TempDir()}
	git(t, s.repo, "remote", "add", "origin", "https://github.com/"+shareSource+".git")
	checks := t.TempDir()
	module := strings.Replace(goCheck(t, "x", "")["fitness/go.mod"], "example.com/repo/fitness", "github.com/"+shareChecks, 1)
	commit(t, checks, map[string]string{"go.mod": module, "changelog/2026-01-01-0000-first.md": "### 2026.01.01.0000\n",
		".fitnessrc.json": "{\n  \"packages\": [\n    \"cmd/fitness-check-zebra\"\n  ]\n}\n"}, "feat: first")
	git(t, s.fork, "init", "-q", "--bare")
	hosts := filepath.Join(t.TempDir(), "gitconfig")
	mustDo(t, os.WriteFile(hosts, []byte(fmt.Sprintf("[user]\n\tname = Ann\n\temail = ann@example.com\n[url %q]\n\tinsteadOf = https://github.com/%s.git\n[url %q]\n\tinsteadOf = https://github.com/%s.git\n",
		checks, shareChecks, s.fork, shareFork)), 0o644))
	s.gh = standIn(t, map[string][]response{"gh": {
		{Match: []string{"repos/" + shareSource + "/contents/.fitnessrc.json"}, Stdout: config},
		{Match: []string{"api repos/" + shareSource}, Stdout: `{"full_name": "` + shareSource + `", "private": true}`},
		{Match: []string{"api repos/" + shareFork}, Stdout: fork},
		{Match: []string{"api repos/" + shareChecks}, Stdout: `{"full_name": "` + shareChecks + `", "default_branch": "main"}`},
		{Match: []string{"issue create"}, Stdout: "https://github.com/" + shareChecks + "/issues/7\n"},
		{Match: []string{"pr create"}, Stdout: "https://github.com/" + shareChecks + "/pull/8\n"},
	}})
	s.env = append(s.gh.env, "GIT_CONFIG_GLOBAL="+hosts)
	return s
}

// The fork as the main branch's config names it, and as GitHub answers for it.
const (
	namesFork = `{"share": {"fork": "` + shareFork + `"}}`
	goodFork  = `{"full_name": "` + shareFork + `", "fork": true, "parent": {"full_name": "` + shareChecks + `"}, "permissions": {"push": true}}`
)

// branches lists what the fork holds.
func (s sharable) branches(t *testing.T) string {
	t.Helper()
	return gitOutput(t, s.fork, "for-each-ref", "--format=%(refname:short)")
}

// sentNothing fails t when anything reached the fork or GitHub.
func (s sharable) sentNothing(t *testing.T) {
	t.Helper()
	if got := s.branches(t); got != "" {
		t.Errorf("the fork must stay empty, got branches %s", got)
	}
	if s.gh.called("gh", "create") {
		t.Errorf("nothing may open on GitHub, got calls %v", s.gh.calls("gh"))
	}
}

// sharedNoTodo runs `fitness share no-todo` with args on a repo with files.
func sharedNoTodo(t *testing.T, files map[string]string, config, fork string, args ...string) (sharable, string, int) {
	t.Helper()
	s := share(t, files, config, fork)
	out, code := fitness(t, s.repo, s.env, append([]string{"share", "no-todo"}, args...)...)
	return s, out, code
}

func Test1480_1(t *testing.T) {
	t.Run("1480.1.1 a Go check, a script, one with a shared name and one that proves a requirement", func(t *testing.T) {
		t.Parallel()
		files := goCheck(t, "no-todo", "survey")
		files["src/app.txt"] = "app\n"
		script := shellCheck("house-rule", "", passing)
		script["fitness/house-rule/check"] += "# reads 'src/app.txt'\n"
		files = with(with(files, script), with(shellCheck("cspell", "", passing), shellCheck("req-0001", "", passing)))
		s := share(t, files, namesFork, goodFork)
		out, code := fitness(t, s.repo, s.env, "share")
		sees(t, out, code, 0, "Ready       no-todo", "Needs port  house-rule", "Shared      cspell", "This repo   req-0001",
			"delete    fitness/cspell", "path src/app.txt", "closest ", "Next: fitness share no-todo")
		s.sentNothing(t)
		if calls := s.gh.calls("gh"); len(calls) > 0 {
			t.Errorf("a survey must ask GitHub nothing, got calls %v", calls)
		}
	})
	t.Run("1480.1.2 another repo that holds the same check under another name", func(t *testing.T) {
		t.Parallel()
		other := example(t, "happyRepo", with(goCheck(t, "no-markers", "copy"), map[string]string{"notes.md": "# Notes\n\nTODO: write.\n"}))
		s := share(t, goCheck(t, "no-todo", "tried"), namesFork, goodFork)
		out, code := fitness(t, s.repo, s.env, "share", "--try="+other)
		sees(t, out, code, 0, filepath.Base(other)+"/no-markers (", "findings  "+filepath.Base(other)+" 1")
		s.sentNothing(t)
	})
	t.Run("a repo with no check of its own", func(t *testing.T) {
		t.Parallel()
		s := share(t, nil, namesFork, goodFork)
		out, code := fitness(t, s.repo, s.env, "share")
		sees(t, out, code, 1, "this repo has no check of its own")
	})
}

func Test1480_2(t *testing.T) {
	t.Run("1480.2.1 a main branch whose config names no fork, though the local copy does", func(t *testing.T) {
		t.Parallel()
		files := with(goCheck(t, "no-todo", "unnamed"), map[string]string{".fitnessrc.json": namesFork})
		s, out, code := sharedNoTodo(t, files, "{}", goodFork, "--yes")
		sees(t, out, code, 1, "names no share.fork", "nothing was sent")
		s.sentNothing(t)
	})
	t.Run("a fork setting that names a repo which is no fork", func(t *testing.T) {
		t.Parallel()
		s, out, code := sharedNoTodo(t, goCheck(t, "no-todo", "unnamed"), namesFork, `{"full_name": "`+shareFork+`", "permissions": {"push": true}}`, "--yes")
		sees(t, out, code, 1, "which is no fork of "+shareChecks, "nothing was sent")
		s.sentNothing(t)
	})
	t.Run("a fork the author may not push to", func(t *testing.T) {
		t.Parallel()
		s, out, code := sharedNoTodo(t, goCheck(t, "no-todo", "unnamed"), namesFork, strings.Replace(goodFork, `"push": true`, `"push": false`, 1), "--yes")
		sees(t, out, code, 1, "you may not push to "+shareFork, "nothing was sent")
		s.sentNothing(t)
	})
	t.Run("1480.2.2 a configured fork and --yes", func(t *testing.T) {
		t.Parallel()
		s, out, code := sharedNoTodo(t, goCheck(t, "no-todo", "sent"), namesFork, goodFork, "--yes")
		sees(t, out, code, 0, "issues/7", "pull/8")
		if got := strings.TrimSpace(s.branches(t)); got != "feat/share-no-todo" {
			t.Errorf("the fork must hold the one new branch, got %q", got)
		}
		sent := gitOutput(t, s.fork, "show", "--format=%s", "feat/share-no-todo")
		for _, want := range []string{"feat(no-todo): add the check", "cmd/fitness-check-no-todo/main.go", "cmd/fitness-check-no-todo/README.md", `"cmd/fitness-check-no-todo",`, "changelog/"} {
			if !strings.Contains(sent, want) {
				t.Errorf("the branch must hold %s, got:\n%s", want, sent)
			}
		}
		if !s.gh.called("gh", "pr create", "--draft", "--repo "+shareChecks, "--head ann:feat/share-no-todo", "Closes #7") {
			t.Errorf("a draft pull request must close the Plan, got calls %v", s.gh.calls("gh"))
		}
	})
}

func Test1480_3(t *testing.T) {
	t.Run("a run without a terminal or --yes", func(t *testing.T) {
		t.Parallel()
		s, out, code := sharedNoTodo(t, goCheck(t, "no-todo", "unasked"), namesFork, goodFork)
		sees(t, out, code, 1, "no-todo builds in "+shareChecks, "cmd/fitness-check-no-todo/main.go", shareFork+", your fork", "add --yes to send it")
		s.sentNothing(t)
	})
	t.Run("a yes piped in, which no person typed", func(t *testing.T) {
		t.Parallel()
		s := share(t, goCheck(t, "no-todo", "piped"), namesFork, goodFork)
		out, code := piped(t, s.repo, "y\n", s.env, "share", "no-todo")
		sees(t, out, code, 1, "add --yes to send it")
		s.sentNothing(t)
	})
	t.Run("--dry-run beside --yes", func(t *testing.T) {
		t.Parallel()
		s, out, code := sharedNoTodo(t, goCheck(t, "no-todo", "dry"), namesFork, goodFork, "--dry-run", "--yes")
		sees(t, out, code, 0, "Dry run, so nothing was sent.")
		s.sentNothing(t)
	})
}

func Test1480_4(t *testing.T) {
	t.Run("1480.4.1 a check whose source names the private repo, its org and one of its files", func(t *testing.T) {
		t.Parallel()
		files := goCheck(t, "no-todo", "SecretApp for Acme, which reads src/payroll.txt")
		files["src/payroll.txt"] = "pay\n"
		s, out, code := sharedNoTodo(t, files, namesFork, goodFork, "--yes")
		sees(t, out, code, 1, "main.go:1: SecretApp", "main.go:1: Acme", "main.go:1: src/payroll.txt", "nothing was sent")
		s.sentNothing(t)
	})
	t.Run("an org's private .github repo, whose fork is the org's own", func(t *testing.T) {
		t.Parallel()
		s := share(t, goCheck(t, "zz-rule", "orgs"), namesFork, goodFork).from(t, "ann/.github")
		out, code := fitness(t, s.repo, s.env, "share", "zz-rule", "--yes")
		sees(t, out, code, 0, "pull/8")
		listed := gitOutput(t, s.fork, "show", "feat/share-zz-rule:.fitnessrc.json")
		if !strings.Contains(listed, "\"cmd/fitness-check-zebra\",\n    \"cmd/fitness-check-zz-rule\"\n") {
			t.Errorf("a check that sorts last must be listed last, got:\n%s", listed)
		}
	})
	t.Run("1480.4.2 a file git does not track beside the check", func(t *testing.T) {
		t.Parallel()
		s := share(t, goCheck(t, "no-todo", "stray"), namesFork, goodFork)
		write(t, s.repo, map[string]string{"fitness/no-todo/notes.txt": "a stray note\n"})
		out, code := fitness(t, s.repo, s.env, "share", "no-todo", "--yes")
		sees(t, out, code, 0, "pull/8")
		if sent := gitOutput(t, s.fork, "show", "feat/share-no-todo"); strings.Contains(sent, "stray note") {
			t.Errorf("an untracked file must stay here, got:\n%s", sent)
		}
	})
	t.Run("1480.4.3 a link to a file outside the check", func(t *testing.T) {
		t.Parallel()
		s := share(t, goCheck(t, "no-todo", "linked"), namesFork, goodFork)
		mustDo(t, os.Symlink("../../README.md", filepath.Join(s.repo, "fitness/no-todo/link.txt")))
		commit(t, s.repo, nil, "test(app): add a link")
		out, code := fitness(t, s.repo, s.env, "share", "no-todo", "--yes")
		sees(t, out, code, 1, "link.txt is no regular file, so it cannot be shared")
		s.sentNothing(t)
	})
	t.Run("a check of several files, whose own names are no secret", func(t *testing.T) {
		t.Parallel()
		files := goCheck(t, "no-todo", "several")
		files["fitness/no-todo/words.go"] = "package main\n\n// words.go holds nothing private.\n"
		s, out, code := sharedNoTodo(t, files, namesFork, goodFork, "--dry-run")
		sees(t, out, code, 0, "cmd/fitness-check-no-todo/words.go")
		s.sentNothing(t)
	})
}

func Test1480_5(t *testing.T) {
	t.Run("1480.5.1 a script check, in a repo whose checks folder has a go.mod", func(t *testing.T) {
		t.Parallel()
		module := goCheck(t, "x", "")["fitness/go.mod"]
		s, out, code := sharedNoTodo(t, with(shellCheck("no-todo", "", passing), map[string]string{"fitness/go.mod": module}), namesFork, goodFork, "--yes")
		sees(t, out, code, 0, "no-todo is a script", "fitness/no-todo/main.go", "fitness/no-todo/main_test.go", "Next: port fitness/no-todo/check")
		s.sentNothing(t)
		if _, err := os.Stat(filepath.Join(s.repo, "fitness/no-todo/main.go")); err != nil {
			t.Errorf("the outline must be written: %v", err)
		}
	})
	t.Run("1480.5.2 an unfinished port, whose tests fail", func(t *testing.T) {
		t.Parallel()
		files := goCheck(t, "no-todo", "unfinished")
		files["fitness/no-todo/main_test.go"] = "package main\n\nimport \"testing\"\n\nfunc TestRule(t *testing.T) { t.Fatal(\"not ported\") }\n"
		s, out, code := sharedNoTodo(t, files, namesFork, goodFork, "--yes")
		sees(t, out, code, 1, "no-todo fails its tests in the checks repo")
		s.sentNothing(t)
	})
}

func Test1480_6(t *testing.T) {
	t.Run("org policy and a local check named like a shared one", func(t *testing.T) {
		t.Parallel()
		files := with(shellCheck("markdown-no-bold-italic", "", passing), map[string]string{"README.md": boldReadme})
		out, code := fitness(t, example(t, "happyRepo", files), nil, "--all")
		sees(t, out, code, 1, "fitness: every repo now gets the markdown-no-bold-italic check, so the shared one runs; delete fitness/markdown-no-bold-italic", "disallowed **bold**")
	})
}
