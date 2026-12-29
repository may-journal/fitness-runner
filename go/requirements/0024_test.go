package requirements

import "testing"

// judgedNone is a pass that read no files.
const judgedNone = `{"ok": true, "errors": [], "filesChecked": 0}`

// decisionCheck is a repo with one shell check, name, whose README links the
// ADR issue it proves.
func decisionCheck(name, verdict string) map[string]string {
	return linkedCheck(name, "[ADR issue](https://github.com/may-journal/example/issues/7)", verdict)
}

// linkedCheck is a repo with one shell check, name, whose README holds link on
// a line of its own.
func linkedCheck(name, link, verdict string) map[string]string {
	files := shellCheck(name, "", verdict)
	files["fitness/"+name+"/README.md"] = "# " + name + "\n\nSmall files read fast.\n\n" + link + "\n"
	return files
}

func Test0024_1(t *testing.T) {
	t.Run("0024.1.1 a check named for its rule that links its ADR issue and judged no files", func(t *testing.T) {
		t.Parallel()
		out, code := fitness(t, example(t, "happyRepo", decisionCheck("small-files", judgedNone)), nil, "check", "small-files")
		sees(t, out, code, 1, "small-files judged no files, so its scan is broken")
	})
	t.Run("0024.1.2 a superseded decision with no program", func(t *testing.T) {
		t.Parallel()
		files := with(decisionCheck("house-rule", passing), decisionCheck("small-files", passing))
		delete(files, "fitness/small-files/check")
		files["fitness/small-files/README.md"] += "\nStatus: Superseded by https://github.com/may-journal/example/issues/8\n"
		out, code := fitness(t, example(t, "happyRepo", files), nil, "check", "house-rule")
		sees(t, out, code, 0)
		passedWith(t, out, "house-rule", "1")
	})
	t.Run("0024.1.3 a survey of a decision's check beside another", func(t *testing.T) {
		t.Parallel()
		files := with(shellCheck("house-rule", "", passing), decisionCheck("small-files", passing))
		out, code := fitness(t, example(t, "happyRepo", files), nil, "share")
		sees(t, out, code, 0, "Needs port  house-rule", "This repo   small-files")
	})
}

func Test0024_2(t *testing.T) {
	cases{
		{"a check that links a Plan and judged no files", func(t *testing.T) {
			t.Parallel()
			files := linkedCheck("small-files", "[Plan](https://github.com/may-journal/example/issues/7)", judgedNone)
			out, code := fitness(t, example(t, "happyRepo", files), nil, "check", "small-files")
			sees(t, out, code, 0)
		}},
	}.run(t)
}

func Test0024_3(t *testing.T) {
	cases{
		{"an adr-NNNN check that judged no files", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", shellCheck("adr-0001", "", judgedNone)), nil, "check", "adr-0001")
			sees(t, out, code, 1, "adr-0001 judged no files, so its scan is broken")
		}},
	}.run(t)
}
