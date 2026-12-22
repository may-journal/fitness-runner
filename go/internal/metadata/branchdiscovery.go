package metadata

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

type branchPR struct {
	aftereffect.Target
	Head    string `json:"head"`
	Source  string `json:"source"`
	Base    string `json:"base"`
	BaseSHA string `json:"baseSHA"`
	URL     string `json:"url"`
	// Repo is the base repo's owner/name, as the pulls read names it.
	Repo string `json:"repo"`
	// Closing are the issues GitHub links the PR to close, read with it.
	Closing []closingIssue `json:"closing,omitempty"`
}

// closingIssue is one issue a PR closes, as the PR read returns it.
type closingIssue struct {
	Number int      `json:"number"`
	Body   string   `json:"body"`
	Labels []string `json:"labels"`
	Repo   string   `json:"repo"`
}

// discoverBranchPR finds the open PR from the local source's branch in the
// base repo gh selects. With one remote and no gh choice, gh reads the
// remote's repo, so one pulls read finds both.
func discoverBranchPR(ctx context.Context, root, branch string) (*branchPR, string, error) {
	source := gitx.OriginSlug(root)
	if source == "" {
		return nil, "", fmt.Errorf("no GitHub origin remote; configure the branch repository first")
	}
	repo, target := "", placeholderRepo(source)
	if !oneUnresolvedRemote(ctx, root) {
		var err error
		if repo, err = branchRepository(ctx, root); err != nil {
			return nil, "", err
		}
		target = repo
	}
	out, err := branchPulls(ctx, root, target, branch)
	if err != nil {
		return nil, "", err
	}
	pr, err := matchingPR(out, source, branch)
	return pr, cmp.Or(repo, baseRepo(pr, source)), err
}

// placeholderRepo names source as the repo of the pulls read, so gh starts
// no git to fill its placeholders. With GH_HOST set the placeholders stay,
// since gh then reads the host from the remote too.
func placeholderRepo(source string) string {
	if os.Getenv("GH_HOST") != "" {
		return "{owner}/{repo}"
	}
	return source
}

// baseRepo is the base repo the pull request names, else source, the
// remote's repo that gh read the pulls from. With no pull request it is empty.
func baseRepo(pr *branchPR, source string) string {
	if pr == nil {
		return ""
	}
	return cmp.Or(pr.Repo, source)
}

// branchRepository is the base repo gh selects.
func branchRepository(ctx context.Context, root string) (string, error) {
	out, err := branchOutput(ctx, root, "repo", "view", "--json", "nameWithOwner", "--jq", ".nameWithOwner")
	return strings.TrimSpace(string(out)), err
}

// branchPulls reads repo's open PRs from branch in one GraphQL read. Each
// brings the issues it closes, so judging its Plans waits on no second read.
func branchPulls(ctx context.Context, root, repo, branch string) ([]byte, error) {
	owner, name, _ := strings.Cut(repo, "/")
	return branchOutput(ctx, root, "api", "graphql", "-f", "owner="+owner, "-f", "name="+name, "-f", "head="+branch, "-f", "query="+pullsQuery, "--jq", pullsFilter)
}

// pullsQuery reads the open PRs from one branch name and the issues each
// closes. A fork's PR from the same name is dropped once read.
const pullsQuery = `query($owner: String!, $name: String!, $head: String!) {
  repository(owner: $owner, name: $name) {
    pullRequests(headRefName: $head, states: OPEN, first: 20) {
      nodes {
        number title body url headRefName baseRefName baseRefOid
        headRepository { nameWithOwner }
        baseRepository { nameWithOwner isPrivate }
        closingIssuesReferences(first: 20) {
          nodes { number body repository { nameWithOwner } labels(first: 30) { nodes { name } } }
        }
      }
    }
  }
}`

// pullsFilter prints each PR pullsQuery read as one branchPR line.
const pullsFilter = `.data.repository.pullRequests.nodes[] | {number, title, body: (.body // ""), head: .headRefName, source: .headRepository.nameWithOwner, base: .baseRefName, baseSHA: .baseRefOid, url, repo: .baseRepository.nameWithOwner, private: (.baseRepository.isPrivate // false), closing: [.closingIssuesReferences.nodes[] | {number, body: (.body // ""), labels: [.labels.nodes[].name], repo: .repository.nameWithOwner}]}`

// remoteConfigs holds each checkout's `git config --get-regexp ^remote\.`
// read, started once, so the read may run beside other git calls.
var remoteConfigs sync.Map

// remoteConfig starts or joins the read of root's remote config and
// returns its output, or false when git failed.
func remoteConfig(ctx context.Context, root string) func() (string, bool) {
	read, _ := remoteConfigs.LoadOrStore(root, sync.OnceValues(func() (string, bool) {
		out, err := exec.CommandContext(ctx, "git", "-C", root, "config", "--get-regexp", `^remote\.`).Output()
		return string(out), err == nil
	}))
	return read.(func() (string, bool))
}

// oneUnresolvedRemote reports whether the checkout has one remote and no
// `gh repo set-default`, so the pulls read needs no `gh repo view`.
func oneUnresolvedRemote(ctx context.Context, root string) bool {
	out, ok := remoteConfig(ctx, root)()
	return ok && os.Getenv("GH_REPO") == "" && remoteURLs(out) == 1
}

// branchNames holds each checkout's current-branch read, started once.
var branchNames sync.Map

// branchName starts or joins the read of root's current branch. Its exit
// code tells a detached HEAD, exit 1, from a failed read.
func branchName(ctx context.Context, root string) func() (string, int, error) {
	read, _ := branchNames.LoadOrStore(root, sync.OnceValue(func() headRead {
		cmd := exec.CommandContext(ctx, "git", "-C", root, "symbolic-ref", "--quiet", "--short", "HEAD")
		out, err := cmd.Output()
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		return headRead{strings.TrimSpace(string(out)), code, err}
	}))
	return func() (string, int, error) {
		r := read.(func() headRead)()
		return r.name, r.code, r.err
	}
}

// headRead is one read of the current branch: its name, git's exit code
// and git's error.
type headRead struct {
	name string
	code int
	err  error
}

// warmBranchReads starts the current branch and remote config reads that
// local-branch opens with, beside its read of the origin. Each later ask
// joins its read.
func warmBranchReads(ctx context.Context, root string) {
	if os.Getenv("FITNESS_INTERNAL_HOOK") != "" || report.Enabled() {
		return
	}
	go branchName(ctx, root)()
	go remoteConfig(ctx, root)()
}

// remoteURLs counts the remote URLs in `git config --get-regexp` output, or
// returns -1 when a remote carries a gh-resolved choice.
func remoteURLs(config string) int {
	urls := 0
	for _, line := range strings.Split(config, "\n") {
		key, _, _ := strings.Cut(line, " ")
		if strings.HasSuffix(key, ".gh-resolved") {
			return -1
		}
		if strings.HasSuffix(key, ".url") {
			urls++
		}
	}
	return urls
}

func currentBranch(ctx context.Context, root string) (string, error) {
	name, code, err := branchName(ctx, root)()
	if err == nil {
		return name, nil
	}
	if code == 1 {
		fmt.Fprintln(os.Stderr, "branch-check: detached HEAD; skipped.")
		return "", nil
	}
	return "", fmt.Errorf("cannot read the current git branch: %w", err)
}

func matchingPR(out []byte, source, branch string) (*branchPR, error) {
	dec := json.NewDecoder(bytes.NewReader(out))
	var matches []*branchPR
	for dec.More() {
		var pr branchPR
		if err := dec.Decode(&pr); err != nil {
			return nil, fmt.Errorf("read GitHub PR response: %w", err)
		}
		if pr.Head != branch || !strings.EqualFold(pr.Source, source) {
			continue
		}
		matches = append(matches, &pr)
	}
	return selectBranchPR(matches, source, branch)
}

// errManyPRs starts the error for a branch with more than one open PR, which
// the repo must settle.
var errManyPRs = errors.New("multiple open PRs match")

func selectBranchPR(matches []*branchPR, source, branch string) (*branchPR, error) {
	switch len(matches) {
	case 0:
		return nil, nil
	case 1:
		return matches[0], nil
	default:
		return nil, fmt.Errorf("%w %s:%s; choose one PR per branch", errManyPRs, source, branch)
	}
}
