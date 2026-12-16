// cspell:ignore autorelease
package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/actions"
)

func init() {
	register("update-release-branch", "Bring main into each open release PR, so its CI runs again on the tree its merge makes, using the automation App's token in GH_TOKEN.", nil, updateReleaseBranch)
	register("record-tag-time", "Write the seconds from MERGED_AT, the merge, to TAGGED_AT, the tag, into the job summary for TAG, warning past 15 s.", nil, recordTagTime)
}

// tagBudget is how long a merged release PR may take to be tagged.
const tagBudget = 15 * time.Second

func recordTagTime(actions.Step, []string) error {
	merged, err := time.Parse(time.RFC3339, env("MERGED_AT"))
	if err != nil {
		return fmt.Errorf("MERGED_AT: %w", err)
	}
	unix, err := strconv.ParseInt(env("TAGGED_AT"), 10, 64)
	if err != nil {
		return fmt.Errorf("TAGGED_AT: %w", err)
	}
	took := time.Unix(unix, 0).Sub(merged).Round(time.Second)
	if took > tagBudget {
		actions.Warning(fmt.Sprintf("Tagging %s took %s from the merge, over %s.", env("TAG"), took, tagBudget))
	}
	return actions.Summary(fmt.Sprintf("### Tagged %s %d s after the merge", env("TAG"), int(took.Seconds())))
}

// pendingRelease labels the open release PR Release Please has not tagged.
const pendingRelease = "autorelease: pending"

// updateReleaseBranch merges main into each open release PR, so its CI reruns
// on the tree its merge makes. A PR GitHub cannot update warns.
func updateReleaseBranch(actions.Step, []string) error {
	var prs []struct {
		Number int `json:"number"`
	}
	if err := actions.GhJSON(&prs, "pr", "list", "--state", "open", "--label", pendingRelease, "--json", "number"); err != nil {
		return err
	}
	for _, pr := range prs {
		number := strconv.Itoa(pr.Number)
		_, answer, err := actions.Call{}.Quiet("gh", "api", "-X", "PUT", actions.RepoPath()+"/pulls/"+number+"/update-branch")
		switch {
		case err == nil:
			actions.Notice("Brought main into release PR #" + number + ", so its CI builds the tree its merge makes.")
		case strings.Contains(strings.ToLower(answer), "no new commits"):
			actions.Notice("Release PR #" + number + " already holds main.")
		default:
			actions.Warning("Could not bring main into release PR #" + number + ", so its tag will find no build of its tree: " + strings.TrimSpace(answer))
		}
	}
	return nil
}
