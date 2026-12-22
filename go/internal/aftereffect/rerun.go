package aftereffect

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// RepoClient reaches repo within ctx, for a command a person or agent runs.
func RepoClient(ctx context.Context, repo string) Client {
	return Client{repo: repo, ctx: ctx, retry: true}
}

// Rerun is what became of the pr-check jobs at a commit. Count is how many
// were rerun, and Running names the jobs that may still fail.
type Rerun struct {
	Count   int
	Running []string
}

// headJobsJQ prints the id of each failed Actions job that left findings, and
// the name of each running job that can hold pr-check.
const headJobsJQ = `.check_runs[] | select(.app.slug == "github-actions") | if .conclusion == "failure" and .output.annotations_count > 0 then "failed\t\(.id)" elif .status != "completed" and (.name | test("(^|/ )(pr-check|fitness)$")) then "running\t\(.name)" else empty end`

// RerunPRCheck reruns each failed job at commit head whose findings are
// pr-check's on pull request n. Its error names the command that reruns each
// job GitHub would not.
func (g Client) RerunPRCheck(n int, head string) (Rerun, error) {
	var done Rerun
	out, err := g.api("--paginate", "--jq", headJobsJQ, "commits/"+head+"/check-runs?per_page=100")
	if err != nil {
		return done, fmt.Errorf("cannot tell whether pr-check failed: %w", err)
	}
	var refused error
	for line := range strings.Lines(string(out)) {
		state, job, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if state == "running" {
			done.Running = append(done.Running, job)
			continue
		}
		reran, err := g.rerunJob(n, job)
		done.Count, refused = done.Count+reran, errors.Join(refused, err)
	}
	return done, refused
}

// rerunJob reruns job id when pr-check failed pull request n in it, and
// returns 1 when it did.
func (g Client) rerunJob(n int, id string) (int, error) {
	jq := fmt.Sprintf(`.[] | select(.annotation_level == "failure" and (.message | startswith("pr-check: #%d:"))) | "found"`, n)
	found, err := g.api("--paginate", "--jq", jq, "check-runs/"+id+"/annotations?per_page=100")
	if err != nil {
		return 0, fmt.Errorf("cannot read what failed in job %s: %w", id, err)
	}
	if len(found) == 0 {
		return 0, nil
	}
	if _, err := g.api("-X", "POST", "--silent", "actions/jobs/"+id+"/rerun"); err != nil {
		return 0, fmt.Errorf("pr-check failed, and it could not be rerun here; run gh api -X POST repos/%s/actions/jobs/%s/rerun once its workflow run ends: %w", g.repo, id, err)
	}
	return 1, nil
}
