package aftereffect

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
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

// headJobsJQ prints the state, id and name of each Actions job that ran.
// A failed job is one that left findings.
const headJobsJQ = `.check_runs[] | select(.app.slug == "github-actions" and .conclusion != "skipped") | [if .status != "completed" then "running" elif .conclusion == "failure" and .output.annotations_count > 0 then "failed" else "done" end, .id, .name] | @tsv`

// checkJob matches the name of a job that can hold pr-check.
var checkJob = regexp.MustCompile(`^(.*/ )?(pr-check|fitness)$`)

// headJob is one job at a commit.
type headJob struct {
	state, name string
	id          int
}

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
	for _, job := range newestJobs(string(out)) {
		switch job.state {
		case "running":
			done.Running = append(done.Running, checkJob.FindAllString(job.name, 1)...)
		case "failed":
			reran, err := g.rerunJob(n, strconv.Itoa(job.id))
			done.Count, refused = done.Count+reran, errors.Join(refused, err)
		}
	}
	return done, refused
}

// newestJobs is the last job of each name in lines. Editing a PR runs a check
// again at one commit, and rerunning both would let one cancel the other.
func newestJobs(lines string) []headJob {
	newest := map[string]headJob{}
	for line := range strings.Lines(lines) {
		f := strings.SplitN(strings.TrimSpace(line), "\t", 3)
		if len(f) < 3 {
			continue
		}
		id, _ := strconv.Atoi(f[1])
		if id > newest[f[2]].id {
			newest[f[2]] = headJob{state: f[0], name: f[2], id: id}
		}
	}
	return slices.SortedFunc(maps.Values(newest), func(a, b headJob) int { return cmp.Compare(a.id, b.id) })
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
