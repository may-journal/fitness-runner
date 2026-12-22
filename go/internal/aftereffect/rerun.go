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

// failedJobsJQ prints the id of each failed Actions job that left findings.
const failedJobsJQ = `.check_runs[] | select(.conclusion == "failure" and .app.slug == "github-actions" and .output.annotations_count > 0) | .id`

// RerunPRCheck reruns each failed job at commit head whose findings are
// pr-check's on pull request n, and returns how many. Its error names the
// command that reruns each job GitHub would not.
func (g Client) RerunPRCheck(n int, head string) (int, error) {
	out, err := g.api("--paginate", "--jq", failedJobsJQ, "commits/"+head+"/check-runs?per_page=100")
	if err != nil {
		return 0, fmt.Errorf("cannot tell whether pr-check failed: %w", err)
	}
	count, refused := 0, error(nil)
	for _, id := range strings.Fields(string(out)) {
		reran, err := g.rerunJob(n, id)
		count, refused = count+reran, errors.Join(refused, err)
	}
	return count, refused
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
