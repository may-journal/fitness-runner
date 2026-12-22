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
	register("verify-release-tag", "Match the tag to version.txt with the Linux release tool, writing the version for later steps.", []string{"version"}, releaseToolStep("verify-tag"))
	register("verify-published", "Download every published asset and its checksums back with the Linux release tool, failing unless each matches the release PR's build and GitHub proves the release workflow attested it, reading attestations with GH_TOKEN.", nil, releaseToolStep("verify-published"))
	register("record-step-times", "Write each finished step of this job and its seconds into the job summary, read from GitHub with GH_TOKEN.", nil, recordStepTimes)
	register("prefetch-candidate", "Seed FITNESS_CACHE_DIR with the release bundle through the VERIFIER program, then download every pinned check with `fitness prefetch` through the candidate installer for PLATFORM.", nil, prefetchCandidate)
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

// jobSteps is one job of a run attempt, as GitHub lists it, with its steps.
type jobSteps struct {
	Name  string `json:"name"`
	Steps []struct {
		Name        string    `json:"name"`
		StartedAt   time.Time `json:"started_at"`
		CompletedAt time.Time `json:"completed_at"`
	} `json:"steps"`
}

// recordStepTimes writes a table of this job's finished steps and their
// seconds, as GitHub timed them, and their total.
func recordStepTimes(actions.Step, []string) error {
	var run struct {
		Jobs []jobSteps `json:"jobs"`
	}
	path := actions.RepoPath() + "/actions/runs/" + env("GITHUB_RUN_ID") + "/attempts/" + env("GITHUB_RUN_ATTEMPT") + "/jobs"
	if err := actions.GhJSON(&run, "api", path); err != nil {
		return err
	}
	lines, total := []string{"### Step times", "", "| Step | Seconds |", "| --- | --- |"}, time.Duration(0)
	for _, job := range run.Jobs {
		if job.Name == env("GITHUB_JOB") {
			lines, total = job.timed(lines)
		}
	}
	return actions.Summary(strings.Join(append(lines, fmt.Sprintf("| Total | %d |", int(total.Seconds()))), "\n"))
}

// timed appends a table row for each finished step of the job to lines, and
// returns them with the steps' total time.
func (job jobSteps) timed(lines []string) ([]string, time.Duration) {
	var total time.Duration
	for _, s := range job.Steps {
		if took := s.CompletedAt.Sub(s.StartedAt); !s.CompletedAt.IsZero() && took >= 0 {
			total += took
			lines = append(lines, fmt.Sprintf("| %s | %d |", s.Name, int(took.Seconds())))
		}
	}
	return lines, total
}

// prefetchCandidate fills the cache a requirement shard installs from: the
// unpublished bundle, then the pinned checks bundle, with no smoke test.
func prefetchCandidate(actions.Step, []string) error {
	if err := actions.RunTool(env("VERIFIER"), "seed"); err != nil {
		return err
	}
	installer, err := candidateInstaller()
	if err != nil {
		return err
	}
	return actions.Run("./"+installer, "--", "prefetch")
}
