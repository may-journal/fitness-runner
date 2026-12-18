package main

import (
	"bufio"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	// prNumber is the "(#N)" a squash merge ends its title with.
	prNumber = regexp.MustCompile(`\(#(\d+)\)$`)
	// fixTitle matches a fix or revert title: `fix(scope): …`, `revert: …`
	// or git's `Revert "…"`.
	fixTitle = regexp.MustCompile(`^(?:(?i:fix|revert)(?:\([^)]*\))?!?:|Revert ")`)
	// revertsCommit is the line git writes into a revert's message.
	revertsCommit = regexp.MustCompile(`This reverts commit ([0-9a-f]{7,40})`)
	// hunkHeader is a -U0 diff hunk's old line range.
	hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? `)
	// blameLine starts each line's entry in git blame --porcelain.
	blameLine = regexp.MustCompile(`^([0-9a-f]{40}) \d+ \d+`)
	// testFile matches tests and test data in any language.
	testFile = regexp.MustCompile(`(^|/)testdata/|_test\.go$|\.(test|spec)\.|Tests\.\w+$`)
)

// commit is one commit on the scanned branch.
type commit struct {
	sha, title, body string
}

// pr is the PR number a commit's title ends with, or 0.
func (c commit) pr() int {
	m := prNumber.FindStringSubmatch(c.title)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// build pairs the branch's fix and revert PRs with their causes and merges
// the pairs into the set.
func build(o options) error {
	found, err := pairs(o)
	if err != nil {
		return err
	}
	old, err := readSet(o.set)
	if err != nil {
		return err
	}
	set := merge(old, found)
	if err := writeJSON(o.set, set); err != nil {
		return err
	}
	fmt.Printf("%d fix and revert PRs: %s. Wrote %s\n", len(set.Bugs), set.tally(), o.set)
	return nil
}

// pairs scans the branch for fix and revert PRs and finds each one's cause.
func pairs(o options) ([]bug, error) {
	commits, err := history(o.root, o.ref)
	if err != nil {
		return nil, err
	}
	byCommit := map[string]commit{}
	for _, c := range commits {
		byCommit[c.sha] = c
	}
	var found []bug
	for _, c := range commits {
		if b, ok := fixOf(c); ok {
			found = append(found, causeOf(o.root, b, c, byCommit))
		}
	}
	return found, nil
}

// history lists ref's first-parent commits, newest first.
func history(root, ref string) ([]commit, error) {
	out, err := git(root, "log", "--first-parent", "--format=%H%x00%s%x00%b%x1e", branch(root, ref))
	if err != nil {
		return nil, err
	}
	var commits []commit
	for _, entry := range strings.Split(out, "\x1e") {
		parts := strings.SplitN(strings.TrimLeft(entry, "\n"), "\x00", 3)
		if len(parts) == 3 {
			commits = append(commits, commit{parts[0], parts[1], parts[2]})
		}
	}
	return commits, nil
}

// branch is ref, else origin/main, else HEAD when there is no origin.
func branch(root, ref string) string {
	if ref != "" {
		return ref
	}
	if _, err := git(root, "rev-parse", "--verify", "-q", "origin/main"); err == nil {
		return "origin/main"
	}
	return "HEAD"
}

// fixOf reads c as a fix or revert PR, when its title says it is one.
func fixOf(c commit) (bug, bool) {
	n := c.pr()
	if n == 0 || !fixTitle.MatchString(c.title) {
		return bug{}, false
	}
	kind := kindFix
	if strings.HasPrefix(strings.ToLower(c.title), "revert") {
		kind = kindRevert
	}
	return bug{Fix: n, FixCommit: c.sha, Kind: kind, Status: statusCandidate}, true
}

// causeOf finds the PR that caused b. That is a revert's named commit, else
// the last PR to touch most code lines the fix changed.
func causeOf(root string, b bug, c commit, byCommit map[string]commit) bug {
	lines := reverted(root, b, c)
	if len(lines) == 0 {
		lines = blamed(root, c.sha)
	}
	cause, n := likeliest(root, lines, byCommit)
	if cause.pr() == 0 {
		b.Status, b.Note = statusDropped, "no causing PR found"
		return b
	}
	b.Cause, b.CauseCommit, b.BlamedLines = cause.pr(), cause.sha, n
	return b
}

// reverted is the commit a revert's message names, or nothing.
func reverted(root string, b bug, c commit) map[string]int {
	m := revertsCommit.FindStringSubmatch(c.body)
	if b.Kind != kindRevert || m == nil {
		return nil
	}
	sha, err := git(root, "rev-parse", "--verify", "-q", m[1]+"^{commit}")
	if err != nil {
		return nil
	}
	return map[string]int{strings.TrimSpace(sha): 1}
}

// likeliest is the commit with a PR number that holds the most lines, the
// newest one on a tie.
func likeliest(root string, lines map[string]int, byCommit map[string]commit) (commit, int) {
	var best commit
	most := 0
	for sha, n := range lines {
		c := commitOf(root, sha, byCommit)
		if c.pr() == 0 {
			continue
		}
		if beats(n, c, most, best) {
			best, most = c, n
		}
	}
	return best, most
}

// beats reports whether c, holding n lines, beats best, holding most.
func beats(n int, c commit, most int, best commit) bool {
	return n > most || n == most && c.pr() > best.pr()
}

// commitOf finds sha on the branch, or reads it from git when a merge
// brought it in.
func commitOf(root, sha string, byCommit map[string]commit) commit {
	if c, ok := byCommit[sha]; ok {
		return c
	}
	return lookup(root, sha)
}

// lookup reads one commit's title.
func lookup(root, sha string) commit {
	out, err := git(root, "log", "-1", "--format=%H%x00%s", sha)
	full, title, ok := strings.Cut(strings.TrimSpace(out), "\x00")
	if err != nil || !ok {
		return commit{sha: sha}
	}
	return commit{sha: full, title: title}
}

// blamed counts, per commit, the lines of the fix's parent that the fix
// removed or changed in code files.
func blamed(root, sha string) map[string]int {
	lines := map[string]int{}
	diff, err := git(root, "-c", "core.quotePath=false", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", sha+"^", sha)
	if err != nil {
		return lines
	}
	for file, ranges := range hunks(diff) {
		blameFile(root, sha+"^", file, ranges, lines)
	}
	return lines
}

// blameFile adds, per commit, the lines of file at rev within ranges.
func blameFile(root, rev, file string, ranges []string, lines map[string]int) {
	args := []string{"blame", "--porcelain"}
	for _, r := range ranges {
		args = append(args, "-L", r)
	}
	out, err := git(root, append(args, rev, "--", file)...)
	if err != nil {
		return
	}
	for _, line := range strings.Split(out, "\n") {
		if m := blameLine.FindStringSubmatch(line); m != nil {
			lines[m[1]]++
		}
	}
}

// hunks maps each code file the diff changed to the old line ranges its
// hunks touch, as git blame -L takes them.
func hunks(diff string) map[string][]string {
	h := hunkReader{ranges: map[string][]string{}}
	scanner := bufio.NewScanner(strings.NewReader(diff))
	scanner.Buffer(make([]byte, 1<<20), 1<<26)
	for scanner.Scan() {
		h.read(scanner.Text())
	}
	return h.ranges
}

// hunkReader reads a -U0 diff line by line. It reads a file name only in
// the header before a file's first hunk, where a removed line can't pass
// for one.
type hunkReader struct {
	header bool
	file   string
	ranges map[string][]string
}

// read takes one diff line.
func (h *hunkReader) read(line string) {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		h.header, h.file = true, ""
	case h.header && strings.HasPrefix(line, "--- "):
		h.file = codeFile(line[len("--- "):])
	case strings.HasPrefix(line, "@@"):
		h.header = false
		h.add(oldRange(line))
	}
}

// add files one hunk's old range under the current code file.
func (h *hunkReader) add(r string) {
	if h.file != "" && r != "" {
		h.ranges[h.file] = append(h.ranges[h.file], r)
	}
}

// codeFile is the path a diff's old file line names, or "" when it is new
// or no code file. Git ends a name holding a space with a tab, and quotes
// one holding other unusual characters.
func codeFile(name string) string {
	name = strings.TrimSuffix(name, "\t")
	if unquoted, err := strconv.Unquote(name); err == nil {
		name = unquoted
	}
	file := strings.TrimPrefix(name, "a/")
	if name == "/dev/null" || !isCode(file) {
		return ""
	}
	return file
}

// oldRange is a hunk header's old lines as "start,+count", or "" for any
// other line. A hunk that only adds lines names the line it follows.
func oldRange(line string) string {
	m := hunkHeader.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	start, _ := strconv.Atoi(m[1])
	count := 1
	if m[2] != "" {
		count, _ = strconv.Atoi(m[2])
	}
	if start == 0 {
		return ""
	}
	return fmt.Sprintf("%d,+%d", start, max(count, 1))
}

// isCode reports whether a fix's change to file can point at a bug: not a
// test, a changelog, prose or a lock file.
func isCode(file string) bool {
	if isTest(file) || strings.HasPrefix(file, "changelog/") {
		return false
	}
	switch path.Ext(file) {
	case ".md", ".txt", ".sum", ".lock":
		return false
	}
	return path.Base(file) != "package-lock.json"
}

// isTest reports whether file is a test or test data.
func isTest(file string) bool {
	return testFile.MatchString(file)
}

// git runs git in root and returns its output.
func git(root string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}
