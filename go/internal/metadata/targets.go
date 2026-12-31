package metadata

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// issueTarget is the JSON the checks that declare checkkit.IssueTargetPath
// read: an issue's title and labels.
type issueTarget struct {
	Title  string   `json:"title"`
	Labels []string `json:"labels"`
}

// targetChecksAt names the checks that declare the issue target. It names
// none for a command without titles or targets, or after an error.
func (c ghCommand) targetChecksAt(targets int, err error) ([]string, error) {
	if err != nil || targets == 0 {
		return nil, err
	}
	if !c.titled || RepoChecks.Targets == nil {
		return nil, nil
	}
	return RepoChecks.Targets(checkkit.IssueTargetPath)
}

// targetErrors runs the checks that declare the issue target on t's title
// and labels.
func (c ghCommand) targetErrors(t target, b blobChecker) []string {
	if len(c.targetChecks) == 0 {
		return nil
	}
	text, err := json.Marshal(issueTarget{Title: t.Title, Labels: append([]string{}, t.Labels...)})
	if err != nil {
		return []string{err.Error()}
	}
	return b.judge(checkkit.IssueTargetPath, c.targetChecks, string(text))
}

// postErrors runs the checks that declare the post target on what t
// publishes in repo. They run after a body's own checks, which say why when
// no check can run.
func (c ghCommand) postErrors(t target, repo string, b blobChecker) []string {
	if !c.posts || RepoChecks.Targets == nil {
		return nil
	}
	checks, err := RepoChecks.Targets(checkkit.PostPath)
	if err != nil {
		return []string{err.Error()}
	}
	if len(checks) == 0 {
		return nil
	}
	return b.judge(checkkit.PostPath, checks, postText(t, repo))
}

// postText is the JSON of what t publishes in repo: a comment's body, or an
// issue's or PR's title and body.
func postText(t target, repo string) string {
	post := checkkit.Post{Repo: strings.ToLower(repo), Title: t.Title, Text: t.Body}
	if t.Comment != nil {
		post.Title = ""
	}
	text, _ := json.Marshal(post)
	return string(text)
}

// skipsUnlabeled reports whether an issue with no kind label goes unchecked.
// No target check found anything, and it has no verdict that must flip.
func skipsUnlabeled(t target, targetErrs []string) bool {
	return len(targetErrs) == 0 && !slices.ContainsFunc(t.Labels, aftereffect.IsVerdictLabel)
}
