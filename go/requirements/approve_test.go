package requirements

import (
	"strings"
	"testing"
)

// engineApproveCases prove 0007.7.1.4: Release approve's engine kind passes
// only the automation App's signed patch or minor engine bump.
func engineApproveCases() cases {
	return cases{
		{"a green engine bump by the automation App moving the engine's minor version, with its changelog entry, then a patch bump in `fitness/go.mod`", greenEngineApprove},
		{"an engine bump by a person, then one on a branch other than `deps/fitness-runner-*`", othersEngineApprove},
		{"an engine bump that also changes a workflow, edits an older changelog entry, renames a file into `go.mod`, or changes no module file", filesEngineApprove},
		{"an engine bump holding a person's commit, then one the App pushed unsigned", commitsEngineApprove},
		{"an engine bump to a new major version, then ones that also move another module in `go.mod` or `go.sum`", movesEngineApprove},
	}
}

// moduleEngineApprove is the engine's module path.
const moduleEngineApprove = "github.com/may-journal/fitness-runner/go"

// goModEngineApprove is a go.mod requiring the engine at engine and the
// golang.org/x/mod module at other.
func goModEngineApprove(engine, other string) string {
	return "module github.com/may-journal/example\n\ngo 1.26\n\nrequire (\n" +
		"\tgolang.org/x/mod " + other + "\n\t" + moduleEngineApprove + " " + engine + "\n)\n"
}

// goSumEngineApprove is the go.sum for goModEngineApprove(engine, other).
func goSumEngineApprove(engine, other string) string {
	return "golang.org/x/mod " + other + " h1:one=\n" +
		"golang.org/x/mod " + other + "/go.mod h1:two=\n" +
		moduleEngineApprove + " " + engine + " h1:three-" + engine + "=\n" +
		moduleEngineApprove + " " + engine + "/go.mod h1:four=\n"
}

// sideEngineApprove is one commit's go.mod and go.sum.
type sideEngineApprove struct{ goMod, goSum string }

// atEngineApprove is a commit with the engine at engine and golang.org/x/mod
// at v0.42.0.
func atEngineApprove(engine string) sideEngineApprove {
	return sideEngineApprove{goModEngineApprove(engine, "v0.42.0"), goSumEngineApprove(engine, "v0.42.0")}
}

// baseEngineApprove is the merge base every engine bump starts from.
var baseEngineApprove = atEngineApprove("v1.90.0")

// entryEngineApprove is the changelog entry the App adds to each bump.
const entryEngineApprove = `{"filename":"changelog/2026-12-20-2051-bump-fitness-runner.md","status":"added"}`

// rootFilesEngineApprove lists a bump's changelog entry, go.mod and go.sum.
var rootFilesEngineApprove = filesReleaseApprove(`[` + entryEngineApprove + `,{"filename":"go.mod","status":"modified"},{"filename":"go.sum","status":"modified"}]`)

// signedEngineApprove lists the App's one commit at abc123, signed by GitHub.
var signedEngineApprove = "[" + commitDependabotApprove("abc123", "may-journal-automation[bot]", "web-flow", true) + "]"

// bumpEngineApprove is an engine bump PR 23 by author on branch, at head
// abc123 on base tip000 with merge base base000.
type bumpEngineApprove struct {
	author, branch, commits string
	files                   response
	dir                     string
	head                    sideEngineApprove
}

// greenBumpEngineApprove is the passing bump, which each case varies.
func greenBumpEngineApprove() bumpEngineApprove {
	return bumpEngineApprove{authorReleaseApprove, "deps/fitness-runner-v1.91.0", signedEngineApprove, rootFilesEngineApprove, "", atEngineApprove("v1.91.0")}
}

// guardEngineApprove runs the engine bump check on b with gh answering as
// GitHub does.
func guardEngineApprove(t *testing.T, b bumpEngineApprove) (replays, string, int, string) {
	t.Helper()
	view := response{Match: []string{"pr view 23 --json author,headRefName"},
		Stdout: `{"author":{"login":"` + b.author + `"},"headRefName":"` + b.branch + `","state":"OPEN","isDraft":false,"headRefOid":"abc123","baseRefOid":"tip000"}` + "\n"}
	raw := func(file, ref, body string) response {
		return response{Match: []string{"contents/" + b.dir + file + "?ref=" + ref}, Stdout: body}
	}
	return runReleaseApprove(t, "Check the engine bump", []response{
		view, b.files, {Match: []string{"pulls/23/commits --paginate"}, Stdout: b.commits + "\n"},
		{Match: []string{"compare/tip000...abc123 --jq .merge_base_commit.sha"}, Stdout: "base000\n"},
		raw("go.mod", "base000", baseEngineApprove.goMod), raw("go.sum", "base000", baseEngineApprove.goSum),
		raw("go.mod", "abc123", b.head.goMod), raw("go.sum", "abc123", b.head.goSum),
	})
}

// refusedEngineApprove asserts b is left to a person with a notice naming
// each of wants, and nothing passed on.
func refusedEngineApprove(t *testing.T, b bumpEngineApprove, wants ...string) replays {
	t.Helper()
	rp, out, code, written := guardEngineApprove(t, b)
	sees(t, out, code, 0, append([]string{"::notice::PR #23 "}, wants...)...)
	if written != "" {
		t.Errorf("an engine bump that %s was passed on: %q", strings.Join(wants, ", "), written)
	}
	return rp
}

// greenEngineApprove walks a qualifying bump from the guard to the approval.
func greenEngineApprove(t *testing.T) {
	t.Parallel()
	nested := greenBumpEngineApprove()
	nested.dir, nested.head = "fitness/", atEngineApprove("v1.90.1")
	nested.files = filesReleaseApprove(`[` + entryEngineApprove + `,{"filename":"fitness/go.mod","status":"modified"},{"filename":"fitness/go.sum","status":"modified"}]`)
	for what, b := range map[string]bumpEngineApprove{"a minor engine bump": greenBumpEngineApprove(), "a patch engine bump in fitness/go.mod": nested} {
		_, out, code, written := guardEngineApprove(t, b)
		sees(t, out, code, 0)
		if written != "sha=abc123\n" {
			t.Errorf("%s was not passed on: output %q\n%s", what, written, out)
		}
	}
	wiredEngineApprove(t)
}

// wiredEngineApprove asserts a passed engine bump waits for green checks and
// is approved at the commit the check passed.
func wiredEngineApprove(t *testing.T) {
	t.Helper()
	checked := map[string]string{"secrets.ready": "true", "engine.sha": "abc123"}
	if !runsReleaseApprove(t, "Wait for green checks", checked) {
		t.Error("a passed engine bump does not wait for green checks")
	}
	if !runsReleaseApprove(t, "Approve the PR", map[string]string{"engine.sha": "abc123", "checks.green": "true"}) {
		t.Error("a green engine bump is not approved")
	}
	for _, step := range []string{"Wait for green checks", "Approve the PR"} {
		if !strings.Contains(sectionReleaseApprove(t, step), "steps.engine.outputs.sha }}") {
			t.Errorf("step %q does not use the commit the engine bump check passed", step)
		}
	}
}

// othersEngineApprove asserts a person's PR, or one off the engine branch,
// stops before its files are read.
func othersEngineApprove(t *testing.T) {
	t.Parallel()
	person := greenBumpEngineApprove()
	person.author = "json-claude-bot"
	branch := greenBumpEngineApprove()
	branch.branch = "build/fitness-runner-v1.90.0"
	for b, want := range map[*bumpEngineApprove]string{
		&person: "is by json-claude-bot, not " + authorReleaseApprove + ", so a person approves it.",
		&branch: "is on branch build/fitness-runner-v1.90.0, not deps/fitness-runner-*, so a person approves it.",
	} {
		if rp := refusedEngineApprove(t, *b, want); rp.called("gh", "pulls/23/files") {
			t.Errorf("a PR that %s had its files read: %q", want, rp.calls("gh"))
		}
	}
}

// filesEngineApprove asserts a file beyond the module files and one new
// changelog entry leaves the bump to a person.
func filesEngineApprove(t *testing.T) {
	t.Parallel()
	more := "changes more than go.mod, go.sum and a new changelog entry, so a person approves it: "
	for want, files := range map[string]string{
		more + ".github/workflows/ci.yml":                       `{"filename":"go.mod","status":"modified"},{"filename":".github/workflows/ci.yml","status":"modified"}`,
		more + "changelog/2026-12-01-0900-old.md":               `{"filename":"go.mod","status":"modified"},{"filename":"changelog/2026-12-01-0900-old.md","status":"modified"}`,
		more + "tools.go, go.mod":                               `{"filename":"go.mod","previous_filename":"tools.go","status":"renamed"}`,
		more + "changelog/b.md":                                 `{"filename":"go.mod","status":"modified"},{"filename":"changelog/a.md","status":"added"},{"filename":"changelog/b.md","status":"added"}`,
		"changes no go.mod or go.sum, so a person approves it.": entryEngineApprove,
	} {
		b := greenBumpEngineApprove()
		b.files = filesReleaseApprove(`[` + files + `]`)
		if rp := refusedEngineApprove(t, b, want); rp.called("gh", "contents/") {
			t.Errorf("a bump that %s had its module files read: %q", want, rp.calls("gh"))
		}
	}
}

// commitsEngineApprove asserts any commit but the App's GitHub-signed ones
// leaves the bump to a person.
func commitsEngineApprove(t *testing.T) {
	t.Parallel()
	for want, commits := range map[string]string{
		"holds commit bbb222 by json-claude-bot": "[" + commitDependabotApprove("aaa111", "may-journal-automation[bot]", "web-flow", true) + "," +
			commitDependabotApprove("bbb222", "json-claude-bot", "json-claude-bot", false) + "]",
		"holds commit ccc333 by may-journal-automation[bot]": "[" + commitDependabotApprove("ccc333", "may-journal-automation[bot]", "may-journal-automation[bot]", false) + "]",
	} {
		b := greenBumpEngineApprove()
		b.commits = commits
		refusedEngineApprove(t, b, want, "not a signed commit by may-journal-automation[bot]")
	}
}

// movesEngineApprove asserts a major engine bump, or a move of any other
// module, leaves the bump to a person.
func movesEngineApprove(t *testing.T) {
	t.Parallel()
	alone := "is not a patch or minor bump of " + moduleEngineApprove + " alone, so a person approves it: "
	major := atEngineApprove("v2.0.0")
	otherMod := sideEngineApprove{goModEngineApprove("v1.91.0", "v0.43.0"), atEngineApprove("v1.91.0").goSum}
	otherSum := sideEngineApprove{atEngineApprove("v1.91.0").goMod, goSumEngineApprove("v1.91.0", "v0.43.0")}
	for want, head := range map[string]sideEngineApprove{
		moduleEngineApprove + " in go.mod moves from v1.90.0 to v2.0.0, not a patch or minor bump":                    major,
		"go.mod changes more than the version of " + moduleEngineApprove:                                              otherMod,
		"go.sum changes golang.org/x/mod":                                                                             otherSum,
		moduleEngineApprove + " in go.mod moves from v1.90.0 to v1.80.0, not a patch or minor bump to a release":      atEngineApprove("v1.80.0"),
		moduleEngineApprove + " in go.mod moves from v1.90.0 to v1.91.0-rc.1, not a patch or minor bump to a release": atEngineApprove("v1.91.0-rc.1"),
	} {
		b := greenBumpEngineApprove()
		b.head = head
		refusedEngineApprove(t, b, alone, want)
	}
}
