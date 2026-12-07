package metadata

import (
	"encoding/json"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// issueTarget is the JSON the checks that declare checkkit.IssueTargetPath
// read: an issue's title and labels.
type issueTarget struct {
	Title  string   `json:"title"`
	Labels []string `json:"labels"`
}

// targetChecksAt names the checks that declare the issue target, or none
// when the command gives no titles or an earlier step failed.
func (c ghCommand) targetChecksAt(err error) ([]string, error) {
	if err != nil || !c.titled || RepoChecks.Targets == nil {
		return nil, err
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
