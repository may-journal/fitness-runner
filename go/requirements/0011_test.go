package requirements

import (
	"strings"
	"testing"
)

func Test0011_1(t *testing.T) {
	cases{
		{"a fitness repo and Claude fed an interpreter inline code: it denies the call with the next step", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			want := []string{"inline code", "Inline scripts vanish and nobody can review them. Save this as scripts/<name> with a usage comment, commit it, then run it."}
			deniedWith(t, repo, want,
				"python3 - <<'EOF'\nprint(1)\nEOF\n",
				"python -c 'print(1)'",
				"/usr/bin/python3.12 -Bc 'print(1)'",
				"node -e 'console.log(1)'",
				"ruby -e 'puts 1'",
				"perl -ne 'print' notes.md",
				"bash <<'EOF'\necho hi\nEOF\n",
				"cat notes.md | python3",
				"cd sub && env X=1 timeout 5 node --eval 'console.log(1)'",
				"bash -c \"python3 -c 'print(1)'\"",
				"php -r 'echo 1;'",
				"perl -i -pe 's/a/b/' notes.md",
				"python3 -v -c 'print(1)'",
				"ruby -v -e 'puts 1'",
				"node --import tsx -e 'console.log(1)'",
				"dash -c \"python3 -c 'print(1)'\"",
			)
		}},
		{"a fitness repo and Claude wrote a script outside scripts/: it denies the call with the next step", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			want := []string{"outside scripts/", "Save this as scripts/"}
			deniedWith(t, repo, want,
				"cat > /tmp/check.py <<'EOF'\nprint(1)\nEOF\n",
				"cat <<'EOF' >/tmp/run.sh\necho hi\nEOF\n",
				"echo 'console.log(1)' > tools/x.js",
				"tee -a ~/go.sh <<< 'echo hi'",
				"cat > /tmp/hello <<'EOF'\n#!/bin/sh\necho hi\nEOF\n",
				"printf x > \"$TMPDIR/a.py\"",
			)
		}},
		{"a fitness repo and Claude ran a checked-in script, a module, or wrote data or a script under scripts/", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			passed(t, repo,
				"python3 scripts/report.py --since 7d",
				"cat data.json | python3 -m json.tool",
				"python3 --version",
				"node scripts/build.js",
				"bash scripts/run.sh <<< 'input'",
				"bash -c 'ls -la'",
				"cat > /tmp/body.md <<'EOF'\n# Notes\n\nShort and clean.\nEOF\n",
				"cat <<'EOF' > /tmp/review.json\n{\"event\": \"COMMENT\"}\nEOF\n",
				"cat > scripts/check.sh <<'EOF'\n#!/bin/sh\necho hi\nEOF\n",
				"go test ./... 2>&1 | tee /tmp/test.log",
				"echo ready > /dev/null",
				"grep '>' main.py",
				"git ls-files '*.py' | xargs python3",
				"node -v",
				"ruby -v",
			)
		}},
	}.run(t)
}

func Test0011_2(t *testing.T) {
	cases{
		{"a fitness repo whose `claudeHook` keys name the interpreters, the scripts folder and the data extensions", func(t *testing.T) {
			t.Parallel()
			config := `{"claudeHook": {"interpreters": ["python3"], "scriptsDir": "tools", "dataExtensions": [".md", ".py"]}}`
			repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": config + "\n"})
			deniedWith(t, repo, []string{"Save this as tools/<name>"}, "python3 -c 'print(1)'")
			deniedWith(t, repo, []string{"outside tools/", "Save this as tools/run.sh"}, "cat > scripts/run.sh <<'EOF'\necho hi\nEOF\n")
			passed(t, repo,
				"node -e 'console.log(1)'",
				"cat > tools/run.sh <<'EOF'\necho hi\nEOF\n",
				"cat > /tmp/data.py <<'EOF'\nVALUES = [1]\nEOF\n",
			)
		}},
		{"a fitness repo whose `claudeHook` key has the wrong type: the hook keeps the defaults", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": `{"claudeHook": {"interpreters": "python3"}}` + "\n"})
			deniedWith(t, repo, []string{"Save this as scripts/<name>"}, "python3 -c 'print(1)'")
		}},
		{"a fitness repo whose Bash call moves into another repo before it writes that repo's scripts", func(t *testing.T) {
			t.Parallel()
			repo, other := example(t, "happyRepo", nil), example(t, "happyRepo", nil)
			passed(t, repo, "cd "+other+" && cat > scripts/x.sh <<'EOF'\necho hi\nEOF\n")
		}},
	}.run(t)
}

func Test0011_3(t *testing.T) {
	cases{
		{"a `[Plan]` title without the Plan label, or a Plan label without the `[Plan]` title, even after a title-only edit", func(t *testing.T) {
			t.Parallel()
			body := planBody("- [ ] Write the tests.")
			out, code, rp := judgeKind(t, "Plan", body, nil, kindGitHub("plan", "question"))
			sees(t, out, code, 1, "Issue-check judges issues by label, so this \\[Plan\\] is never checked. Add the Plan label, or drop the \\[Plan\\] prefix.")
			if !labeledOn(rp, kindIssue, "fitness-invalid") {
				t.Errorf("want fitness-invalid on the unlabeled Plan, got gh calls %q", rp.calls("gh"))
			}
			out, code, _ = judgeKind(t, "", body, nil, kindGitHub("plan", "Plan"))
			sees(t, out, code, 1, "the Plan label needs a title that starts with \\[Plan\\]", "Rename it to")
			out, code, _ = judgeKind(t, "Epic", body, nil, kindGitHub("plan", "Plan"))
			sees(t, out, code, 1, "this \\[Epic\\] is never checked", "the Plan label needs a title that starts with \\[Plan\\]")
			issue := map[string]any{"number": 21, "title": kindTitle(""), "body": body, "labels": []map[string]string{{"name": "Plan"}}}
			retitled := map[string]any{"action": "edited", "issue": issue, "changes": map[string]any{"title": map[string]any{"from": kindTitle("Plan")}}}
			out, code, _ = ghRun(t, "issue-check", "issues", retitled, nil, kindGitHub("plan", "Plan"))
			sees(t, out, code, 1, "the Plan label needs a title that starts with \\[Plan\\]")
		}},
		{"a repo whose Bug template titles issues `[Bug]`, and one whose bug template names no prefix", func(t *testing.T) {
			t.Parallel()
			bug := "---\nname: Bug\ntitle: \"[Bug] Short name\"\nlabels: Bug\n---\n\n> REPLACE-ME\n"
			out, code, _ := judgeKind(t, "", "> The app crashes on launch.\n", map[string]string{".github/ISSUE_TEMPLATE/bug.md": bug}, kindGitHub("bug", "Bug"))
			sees(t, out, code, 1, "the Bug label needs a title that starts with \\[Bug\\]")
			plain := strings.Replace(bug, "title: \"[Bug] Short name\"\n", "", 1)
			out, _, _ = judgeKind(t, "", "> The app crashes on launch.\n", map[string]string{".github/ISSUE_TEMPLATE/bug.md": plain}, kindGitHub("bug", "Bug"))
			if strings.Contains(out, "needs a title") {
				t.Errorf("want no title rule for a template without a prefix:\n%s", out)
			}
		}},
	}.run(t)
}

func Test0011_4(t *testing.T) {
	cases{
		{"`issueKinds` in `.fitnessrc.json` adding the `[Task]` prefix for the Plan label, or dropping `[ADR]`", func(t *testing.T) {
			t.Parallel()
			files := map[string]string{".fitnessrc.json": `{"issueKinds": {"[Task]": "Plan"}}` + "\n"}
			body := planBody("- [ ] Write the tests.")
			for _, kind := range []string{"Task", "Plan"} {
				out, code, _ := judgeKind(t, kind, body, files, kindGitHub("plan", "Plan"))
				sees(t, out, code, 0, "Passed.")
			}
			out, code, _ := judgeKind(t, "Task", body, files, kindGitHub("plan", "question"))
			sees(t, out, code, 1, "this \\[Task\\] is never checked. Add the Plan label")
			dropped := map[string]string{".fitnessrc.json": `{"issueKinds": {"[ADR]": ""}}` + "\n"}
			out, code, _ = judgeADR(t, "Store notes in SQLite", adrIssueBody, dropped)
			sees(t, out, code, 0, "Passed.")
		}},
	}.run(t)
}
