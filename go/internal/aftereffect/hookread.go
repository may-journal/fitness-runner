package aftereffect

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// Login is the account gh posts as with env added to this process's own.
func Login(ctx context.Context, env []string) (string, error) {
	return ghLine(ctx, "", env, "api", "user", "--jq", ".login")
}

// PullNumber is the number of the PR gh picks in dir for args, such as a
// branch or none for the current one.
func PullNumber(ctx context.Context, dir string, args ...string) (int, error) {
	args = append([]string{"pr", "view"}, args...)
	line, err := ghLine(ctx, dir, nil, append(args, "--json", "number", "--jq", ".number")...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(line)
}

// pullQuery reads the PR a GraphQL node is.
const pullQuery = `query($id: ID!) { node(id: $id) { ... on PullRequest { number repository { nameWithOwner } } } }`

// PullNode is the repo and number of the PR a GraphQL node is, or "" and 0
// for a node of another kind.
func PullNode(ctx context.Context, id string) (repo string, number int, err error) {
	line, err := ghLine(ctx, "", nil, "api", "graphql", "-f", "query="+pullQuery, "-f", "id="+id,
		"--jq", `.data.node | select(.number) | "\(.repository.nameWithOwner) \(.number)"`)
	if err != nil || line == "" {
		return "", 0, err
	}
	repo, digits, _ := strings.Cut(line, " ")
	number, err = strconv.Atoi(digits)
	return strings.ToLower(repo), number, err
}

// IsPull reports whether issue n is a PR.
func (g Client) IsPull(n int) (bool, error) {
	out, err := g.api("--jq", `has("pull_request")`, "issues/"+strconv.Itoa(n))
	return strings.TrimSpace(string(out)) == "true", err
}

// FileText is the text of the file at path on the default branch, or "" when
// the repo has none.
func (g Client) FileText(path string) (string, error) {
	o := ghQuiet(g.ctx, "", nil, "api", "-H", "Accept: application/vnd.github.raw", "repos/"+g.repo+"/contents/"+path)
	if goneREST(o.Stderr) {
		return "", nil
	}
	return o.Stdout, checkkit.GHErr(g.ctx, o)
}

// ghLine runs gh as ghQuiet does, and returns its output trimmed.
func ghLine(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	o := ghQuiet(ctx, dir, env, args...)
	return strings.TrimSpace(o.Stdout), checkkit.GHErr(ctx, o)
}

// ghQuiet runs gh in dir with env added, and keeps what it says off the
// terminal.
func ghQuiet(ctx context.Context, dir string, env []string, args ...string) checkkit.Outcome {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	return checkkit.Exec(cmd)
}
