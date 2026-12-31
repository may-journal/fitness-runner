package checkkit

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// The virtual paths of the documents that are not repo files, which a
// check's Files pattern names as it names files. A check reads one through
// `--body-file`, or a commit message through FITNESS_CTX_MESSAGE.
const (
	// CommitMessagePath is the commit message a commit-msg hook judges.
	CommitMessagePath = ".git/COMMIT_EDITMSG"
	// HistoryPath is the branch's history, which every run of the repo's
	// files has and a piped text lacks.
	HistoryPath = ".git/logs/HEAD"
	// PullBodyPath is a pull request description.
	PullBodyPath = ".fitness/github/pull/body.md"
	// CommentBodyPath is an issue or pull request comment.
	CommentBodyPath = ".fitness/github/comment/body.md"
	// BlobPath is a text piped to `fitness --blob`, unless `--as` names
	// another path.
	BlobPath = ".fitness/blob.md"
	// BashCommandPath is a Bash command an agent will run, as JSON holding
	// its command and cwd. Only checks that declare it get it.
	BashCommandPath = ".fitness/targets/bash-command.json"
	// IssueTargetPath is an issue's title and labels, as JSON. Only checks
	// that declare it get it.
	IssueTargetPath = ".fitness/targets/issue.json"
	// PostPath is everything one GitHub post publishes, as a Post in JSON,
	// before it goes out and again on GitHub. Only checks that declare it get it.
	PostPath = ".fitness/targets/post.json"
)

// Post is the JSON a check reads at PostPath. It is one issue, pull request,
// comment, release or other text that GitHub publishes.
type Post struct {
	// Repo is the owner/repo it goes to in lower case, or empty when the
	// command doesn't say, as for a gist.
	Repo string `json:"repo"`
	// Title is the post's title, or empty when it sends none.
	Title string `json:"title"`
	// Text is every other text it publishes, one below the other.
	Text string `json:"text"`
	// Unread marks a post with text the shell builds, which Title and Text
	// hold only in part.
	Unread bool `json:"unread"`
}

// Declares reports whether d's own Files pattern names the target at
// virtual path doc. It finds doc, but no made-up file beside it or named
// alike elsewhere, so a pattern finding every JSON file declares none.
func Declares(d Describe, doc string) bool {
	if d.Files == "" {
		return false
	}
	p, err := PatternsOf(Describe{Files: d.Files, Exclude: d.Exclude})
	beside, elsewhere := path.Dir(doc)+"/undeclared"+path.Ext(doc), "undeclared/"+path.Base(doc)
	return err == nil && p.Matches(doc) && !p.Matches(beside) && !p.Matches(elsewhere)
}

// BodyPattern finds the virtual path of every GitHub body and piped text.
const BodyPattern = `^\.fitness/(github/|blob\.md$)`

// GitPattern finds the commit message and branch history paths.
const GitPattern = `^\.git/(COMMIT_EDITMSG|logs/HEAD)$`

// IssueBodyPath is the virtual path of an issue body of kind label kind,
// such as Plan. An unlabeled issue's kind is `issue`.
func IssueBodyPath(kind string) string {
	if kind == "" {
		kind = "issue"
	}
	return ".fitness/github/issue/" + strings.ReplaceAll(strings.ToLower(kind), " ", "-") + ".md"
}

// Effective maps d's deprecated Scope and Blob onto Files, Exclude and
// Requires, keeping d's own Files.
func Effective(d Describe) Describe {
	if d.Files == "" {
		d.Files = scopePattern(d)
	}
	// A check never meets a virtual document it does not read.
	d.Exclude = excluding(d.Exclude, BodyPattern, JudgesText(d))
	d.Exclude = excluding(d.Exclude, GitPattern, JudgesGit(d))
	d.Requires = scopeRequires(d)
	return d
}

// excluding is exclude, plus pattern unless the check reads what it finds.
func excluding(exclude, pattern string, reads bool) string {
	if reads || strings.Contains(exclude, pattern) {
		return exclude
	}
	return either(exclude, pattern)
}

// scopeRequires is d's Requires plus history for scope git, or github for
// scope github.
func scopeRequires(d Describe) []Requirement {
	switch d.Scope {
	case ScopeGit:
		return with(d.Requires, RequiresHistory)
	case ScopeGitHub:
		return with(d.Requires, RequiresGitHub)
	}
	return d.Requires
}

// JudgesText reports whether d reads a text through `--body-file`. It sets
// Blob or scope blob, or its own Files finds the body paths by their folder.
func JudgesText(d Describe) bool {
	return d.Blob || d.Scope == ScopeBlob || finds(d.Files, ".fitness/", PullBodyPath, CommentBodyPath, IssueBodyPath(""), BlobPath)
}

// JudgesGit reports whether d reads the commit message or the branch
// history. Its Files finds their paths by their folder.
func JudgesGit(d Describe) bool {
	return finds(d.Files, ".git/", CommitMessagePath, HistoryPath)
}

// finds reports whether pattern names virtual folder. Its literal prefix
// starts there, or it finds one of paths and misses the file name alone.
func finds(pattern, folder string, paths ...string) bool {
	re, err := compile(pattern)
	if pattern == "" || err != nil {
		return false
	}
	prefix, _ := re.LiteralPrefix()
	return strings.HasPrefix(prefix, folder) || slices.ContainsFunc(paths, func(p string) bool {
		return re.MatchString(p) && !re.MatchString(path.Base(p))
	})
}

// scopePattern is the Files pattern d's Scope stands for, or "" for every path.
func scopePattern(d Describe) string {
	switch {
	case d.Scope == ScopeBlob:
		return BodyPattern
	case d.Scope == ScopeGit && d.Blob:
		return either(GitPattern, BodyPattern)
	case d.Scope == ScopeGit:
		return GitPattern
	}
	return ""
}

// either is the pattern finding what a or b finds; an empty a adds nothing.
func either(a, b string) string {
	if a == "" {
		return b
	}
	return "(?:" + a + ")|(?:" + b + ")"
}

// with is requires plus r, once.
func with(requires []Requirement, r Requirement) []Requirement {
	if slices.Contains(requires, r) {
		return requires
	}
	return append(slices.Clone(requires), r)
}

// compiledPatterns holds each pattern this process compiled. A run asks
// for the same checks' patterns many times, and a check declares few.
var compiledPatterns sync.Map

// compile compiles pattern, once per process.
func compile(pattern string) (*regexp.Regexp, error) {
	if re, ok := compiledPatterns.Load(pattern); ok {
		return re.(*regexp.Regexp), nil
	}
	re, err := regexp.Compile(pattern)
	if err == nil {
		compiledPatterns.Store(pattern, re)
	}
	return re, err
}
