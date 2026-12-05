package requirements

import (
	"regexp"
	"slices"
	"testing"
)

// changedGo is a small formatted Go file whose one constant holds word.
func changedGo(word string) string {
	return "// Command tool prints nothing.\npackage main\n\n// word is the word.\nconst word = \"" + word + "\"\n\nfunc main() { _ = word }\n"
}

// reusedNames lists the checks whose pass the run reused, sorted.
func reusedNames(report perfReport) []string {
	var names []string
	for _, c := range report.Checks {
		if c.Reused {
			names = append(names, c.Name)
		}
	}
	slices.Sort(names)
	return names
}

// reads reports whether the check declares that it reads file: it requires
// the repo, or its patterns find the file.
func (c listedCheck) reads(t *testing.T, file string) bool {
	t.Helper()
	if slices.Contains(c.Requires, "repo") {
		return true
	}
	found := c.Files == "" || regexp.MustCompile(c.Files).MatchString(file)
	return found && (c.Exclude == "" || !regexp.MustCompile(c.Exclude).MatchString(file))
}

// startsReaders runs the suite in repo after file changed. It asserts the
// run reused exactly the passes in stood whose check does not read file.
func startsReaders(t *testing.T, repo string, stood []string, file, kept, started string) {
	t.Helper()
	want := keptPasses(t, repo, stood, file)
	out, report := withReport(t, repo)
	if got := reusedNames(report); !slices.Equal(got, want) {
		t.Errorf("after %s changed, the run must reuse exactly the passes of the checks that do not read it\n got %q\nwant %q\n%s", file, got, want, out)
	}
	if !slices.Contains(want, kept) || slices.Contains(want, started) {
		t.Errorf("after %s changed, %s must keep its pass and %s must run again; the checks to keep theirs are %q", file, kept, started, want)
	}
	if !slices.Contains(stood, started) {
		t.Errorf("%s must have had a pass to lose before %s changed; the passes that stood were %q", started, file, stood)
	}
}

// keptPasses lists, sorted, the checks in stood that do not declare that
// they read file.
func keptPasses(t *testing.T, repo string, stood []string, file string) []string {
	t.Helper()
	var kept []string
	for _, c := range listJSON(t, repo) {
		if slices.Contains(stood, c.Name) && !c.reads(t, file) {
			kept = append(kept, c.Name)
		}
	}
	slices.Sort(kept)
	return kept
}
