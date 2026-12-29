package sharing

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// repoInfo is what GitHub says of one repo.
type repoInfo struct {
	Name     string `json:"full_name"`
	Private  bool   `json:"private"`
	Fork     bool   `json:"fork"`
	Branch   string `json:"default_branch"`
	Upstream struct {
		Name string `json:"full_name"`
	} `json:"parent"`
	Can struct {
		Push   bool `json:"push"`
		Triage bool `json:"triage"`
	} `json:"permissions"`
}

// readRepo asks GitHub for the repo named slug, as owner/name.
func readRepo(ctx context.Context, slug string) (repoInfo, error) {
	var info repoInfo
	out, err := gh(ctx, "api", "repos/"+slug)
	if err == nil {
		err = json.Unmarshal([]byte(out), &info)
	}
	if err != nil {
		return info, fmt.Errorf("cannot read %s on GitHub: %w", slug, err)
	}
	return info, nil
}

// gh runs gh and returns what it printed, trimmed.
func gh(ctx context.Context, args ...string) (string, error) {
	o := checkkit.Exec(exec.CommandContext(ctx, "gh", args...))
	return strings.TrimSpace(o.Stdout), checkkit.GHErr(ctx, o)
}

// Route is where a check goes: from the source repo, through the author's
// fork, to the checks repo.
type Route struct {
	Source, Fork, Checks repoInfo
}

// FindRoute reads the route from source, as owner/name, to the checks repo.
// It fails unless share.fork in source's config on GitHub names a fork of the
// checks repo the author may push to.
func FindRoute(ctx context.Context, source string) (Route, error) {
	fork, err := configuredFork(ctx, source)
	if err != nil {
		return Route{}, err
	}
	var r Route
	for slug, into := range map[string]*repoInfo{source: &r.Source, fork: &r.Fork, conf.ChecksRepo(): &r.Checks} {
		if *into, err = readRepo(ctx, slug); err != nil {
			return Route{}, err
		}
	}
	return r, r.check()
}

// configuredFork is share.fork in the config GitHub holds on source's
// default branch, so an edit nobody merged sends nothing.
func configuredFork(ctx context.Context, source string) (string, error) {
	where := conf.FileName + " on " + source + "'s default branch"
	text, err := aftereffect.ReadOnlyClient(ctx, source).FileText(conf.FileName)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", where, err)
	}
	var cfg conf.Config
	if err := json.Unmarshal([]byte(cmp.Or(text, "{}")), &cfg); err != nil {
		return "", fmt.Errorf("%s: %w", where, err)
	}
	if cfg.Share.Fork == "" {
		return "", fmt.Errorf("%s names no share.fork; fork %s, set \"share\": {\"fork\": \"you/your-fork\"} and merge that first", where, conf.ChecksRepo())
	}
	return cfg.Share.Fork, nil
}

// check fails a route whose fork is no fork of the checks repo, or one the
// author may not push to.
func (r Route) check() error {
	switch {
	case !r.Fork.Fork || !strings.EqualFold(r.Fork.Upstream.Name, r.Checks.Name):
		return fmt.Errorf("share.fork names %s, which is no fork of %s; name your fork of it", r.Fork.Name, r.Checks.Name)
	case !r.Fork.Can.Push:
		return fmt.Errorf("you may not push to %s, the fork share.fork names", r.Fork.Name)
	}
	return nil
}

// public reports whether anyone may read what the route sends.
func (r Route) public() bool {
	return !r.Fork.Private || !r.Checks.Private
}

// publicRepos are the repos of the route and of fitness that anyone may read.
func (r Route) publicRepos() []string {
	names := []string{conf.DefaultChecksRepo, conf.DefaultReleaseRepo}
	for _, repo := range []repoInfo{r.Fork, r.Checks} {
		if !repo.Private {
			names = append(names, repo.Name)
		}
	}
	return names
}

// gitVars are the variables a git hook sets, which would point a clone's git
// calls at the repo the hook runs in.
var gitVars = []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY"}

// git runs git in dir with the login gh holds, and returns what it
// printed, trimmed.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "credential.https://github.com.helper=!gh auth git-credential"}, args...)...)
	return output(cmd, dir)
}

// output runs cmd in dir and returns what it printed, trimmed. A failure
// carries the command and all it said.
func output(cmd *exec.Cmd, dir string) (string, error) {
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(gitVars, name)
	})
	o := checkkit.ExecCombined(cmd)
	said := strings.TrimSpace(o.Stdout)
	if o.Err != nil {
		return said, errors.Join(fmt.Errorf("%s: %w", strings.Join(cmd.Args, " "), o.Err), errors.New(said))
	}
	return said, nil
}

// remote is the address git reads and pushes a repo at.
func remote(slug string) string {
	return "https://github.com/" + slug + ".git"
}
