package requirements

import "testing"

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
	}.run(t)
}

func Test0011_4(t *testing.T) {
	cases{
		{"`issueKinds` in `.fitnessrc.json` mapping the `[Task]` prefix to the Plan label", func(t *testing.T) {
			t.Parallel()
			files := map[string]string{".fitnessrc.json": `{"issueKinds": {"[Task]": "Plan"}}` + "\n"}
			body := planBody("- [ ] Write the tests.")
			out, code, _ := judgeKind(t, "Task", body, files, kindGitHub("plan", "Plan"))
			sees(t, out, code, 0, "Passed.")
			out, code, _ = judgeKind(t, "Plan", body, files, kindGitHub("plan", "Plan"))
			sees(t, out, code, 1, "the Plan label needs a title that starts with \\[Task\\]")
			out, code, _ = judgeKind(t, "Task", body, files, kindGitHub("plan", "question"))
			sees(t, out, code, 1, "this \\[Task\\] is never checked. Add the Plan label")
		}},
	}.run(t)
}
