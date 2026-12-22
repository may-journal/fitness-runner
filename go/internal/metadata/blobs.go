package metadata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// docChecks are the prose and markdown checks every body and comment gets.
// They read the body through --body-file, with --root at the checkout so
// their config resolves.
var docChecks = []string{
	"prose-budget",
	"text-readability",
	"markdown-no-bold-italic",
	"mermaid-callouts",
	"mermaid-callout-why",
	"mermaid-diagram-prose",
	"mermaid-diagram-table-gap",
	"mermaid-legend",
	"mermaid-syntax",
	"cspell",
}

// bodyChecks are docChecks plus open-questions: the checks every issue and
// PR body gets, while a comment gets docChecks alone.
var bodyChecks = append(slices.Clone(docChecks), "open-questions")

// target is one issue or PR a GitHub command judges.
type target = aftereffect.Target

// RepoChecks applies a repo's own check settings to the GitHub commands, and
// left nil, no check runs, so each fails closed. Reaches, when set, reports
// whether a check's files and exclude patterns let a body's virtual path
// reach it.
var RepoChecks struct {
	Find    func(name string) (checkkit.Program, error)
	Off     func(name string) bool
	Reaches func(name, doc string) bool
	// Targets names the checks declaring the target at a virtual path.
	Targets func(doc string) ([]string, error)
}

// blobChecker runs installed check binaries on a GitHub blob, an issue or PR
// body, saved to a file the checks read with --body-file.
type blobChecker struct {
	root string
	// extra holds more arguments for the checks it names, such as the PR a
	// body belongs to.
	extra map[string][]string
	// judged, when set, counts the checks that ran and judged, for the
	// verdict's last-run line.
	judged *atomic.Int64
}

// judge runs each check that body's virtual path doc reaches on body, and
// returns their findings.
func (b blobChecker) judge(doc string, checks []string, body string) []string {
	file, err := WriteDocument(body, doc)
	if err != nil {
		return []string{err.Error()}
	}
	defer os.Remove(file)
	ran := make([]bool, len(checks))
	found := par.Map(len(checks), len(checks), func(i int) []string {
		if skips(checks[i], doc) {
			return nil
		}
		errs := b.errorsOf(checks[i], append([]string{"--root", b.root, "--body-file", file}, b.extra[checks[i]]...)...)
		ran[i] = !aftereffect.NoneRan(errs)
		return errs
	})
	b.count(ran)
	if slices.Contains(ran, true) {
		return aftereffect.Partly(slices.Concat(found...))
	}
	return slices.Concat(found...)
}

// count adds the checks that ran to judged, when set.
func (b blobChecker) count(ran []bool) {
	if b.judged == nil {
		return
	}
	for _, r := range ran {
		if r {
			b.judged.Add(1)
		}
	}
}

// skips reports whether the repo turns check name off, or its patterns leave
// out the body at virtual path doc.
func skips(name, doc string) bool {
	return RepoChecks.Off != nil && RepoChecks.Off(name) || RepoChecks.Reaches != nil && !RepoChecks.Reaches(name, doc)
}

// errorsOf runs one check and returns its errors. A check that prints no
// result fails closed with a finding saying why it could not run.
func (b blobChecker) errorsOf(name string, args ...string) []string {
	var res checkkit.Result
	out, why := execCheck(name, args)
	if err := json.Unmarshal(checkkit.LastJSONLine(out), &res); err != nil {
		return []string{aftereffect.NotRun(name, reason(why))}
	}
	return res.Errors
}

// reason is why a check gave no result, empty when nothing says.
func reason(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// closedIssues lists the issues body closes, parsed by pr-closes-issue so the
// Plan side and PR side share one keyword set.
func (b blobChecker) closedIssues(body string) []int {
	file, err := WriteBody(body)
	if err != nil {
		return nil
	}
	defer os.Remove(file)
	var nums []int
	out, _ := execCheck("pr-closes-issue", []string{"--emit-closed", "--body-file", file})
	_ = json.Unmarshal(checkkit.LastJSONLine(out), &nums)
	return nums
}

// errNoChecks is why a check gave no result when the command has no checks.
var errNoChecks = errors.New("this command has no checks set up")

// execCheck runs check name and returns its stdout, and the error that kept
// it from running or ended it. A failing check still prints its JSON result,
// so the caller reads stdout first.
func execCheck(name string, args []string) ([]byte, error) {
	if RepoChecks.Find == nil {
		return nil, errNoChecks
	}
	program, err := RepoChecks.Find(name)
	if err != nil {
		return nil, err
	}
	var stdout bytes.Buffer
	err = checkkit.Run(func() *exec.Cmd {
		cmd := program.Command(args...)
		cmd.Stdout, cmd.Stderr = &stdout, os.Stderr
		return cmd
	})
	return stdout.Bytes(), err
}

// WriteBody saves body to a temp file for the --body-file checks; the caller
// removes it.
func WriteBody(body string) (string, error) {
	return WriteDocument(body, checkkit.BlobPath)
}

// WriteDocument saves body, judged at path doc, to a temp file ending in
// doc's extension. A check that reads the file's type sees doc's, and
// the caller removes the file.
func WriteDocument(body, doc string) (string, error) {
	f, err := os.CreateTemp("", "fitness-body-*"+path.Ext(doc))
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = f.WriteString(body)
	return f.Name(), err
}

// linkedIssue is an issue a PR closes, as read from GitHub.
type linkedIssue struct {
	number int
	body   string
	labels []string
}

// prLinks judges a PR's title, changelog entry, closing keywords and embedded
// images, and the checklist of each issue it closes, side by side.
func prLinks(t target, gh aftereffect.Client, b blobChecker) []string {
	title := beside(func() []string { return b.errorsOf("semantic-commit", "--message", t.Title) })
	entry := beside(func() []string { return changelogErrors(t, gh) })
	images := beside(func() []string { return imageErrors(t, gh) })
	closed, readErrs := readIssues(b.closedIssues(t.Body), gh)
	unfinished := beside(func() []string { return checklistErrors(closed, b) })
	required := requiredClosures(closed, b)
	if len(readErrs) > 0 {
		required = nil // a failed read leaves the closed list incomplete, so no closure is judged
	}
	closes := closesErrors(t.Body, required, b)
	return slices.Concat(title(), entry(), readErrs, closes, unfinished(), images())
}

// checklistErrors judges the checklist of each issue the PR closes.
func checklistErrors(closed []linkedIssue, b blobChecker) []string {
	var errs []string
	for _, i := range closed {
		for _, e := range b.judge(issuePath(b.root, i.labels), []string{"issue-checklist"}, i.body) {
			errs = append(errs, fmt.Sprintf("PR closes #%d, which has an %s; tick it once it is done, or stop closing #%d", i.number, e, i.number))
		}
	}
	return errs
}

// issueReaders bounds how many gh issue reads run at once, which keeps a PR
// that closes many issues under GitHub's secondary rate limit.
const issueReaders = 4

// readIssues reports incomplete validation rather than silently accepting
// an inaccessible issue. It reads up to issueReaders issues at once and
// keeps nums' order in both results.
func readIssues(nums []int, gh aftereffect.Client) ([]linkedIssue, []string) {
	type read struct {
		issue linkedIssue
		err   error
	}
	reads := par.Map(len(nums), issueReaders, func(i int) read {
		body, labels, err := gh.Issue(nums[i])
		return read{linkedIssue{nums[i], body, labels}, err}
	})
	var issues []linkedIssue
	var errs []string
	for _, r := range reads {
		if r.err == nil {
			issues = append(issues, r.issue)
		} else {
			errs = append(errs, readFailure(fmt.Sprintf("cannot validate linked issue #%d: %v; check gh authentication and network access, then retry", r.issue.number, r.err), r.err))
		}
	}
	return issues, errs
}

// requiredClosures returns the issues a PR must also close: for each Plan it
// closes, the issues that Plan itself closes.
func requiredClosures(closed []linkedIssue, b blobChecker) []int {
	var required []int
	seen := map[int]bool{}
	for _, i := range closed {
		if !aftereffect.HasLabel(i.labels, "Plan") {
			continue
		}
		for _, m := range b.closedIssues(i.body) {
			if !seen[m] {
				seen[m] = true
				required = append(required, m)
			}
		}
	}
	return required
}

// closesErrors runs pr-closes-issue on body, requiring each of required to
// be closed too.
func closesErrors(body string, required []int, b blobChecker) []string {
	file, err := WriteBody(body)
	if err != nil {
		return []string{err.Error()}
	}
	defer os.Remove(file)
	args := []string{"--body-file", file}
	if len(required) > 0 {
		nums := make([]string, len(required))
		for i, n := range required {
			nums[i] = strconv.Itoa(n)
		}
		args = append(args, "--require-close="+strings.Join(nums, ","))
	}
	return b.errorsOf("pr-closes-issue", args...)
}
