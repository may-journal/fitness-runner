package conf

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// ReleaseRepoEnv names the GitHub repo, as owner/name, whose releases hold
// the engine an install downloads, else DefaultReleaseRepo. A source build
// installs that repo's own module path, so its go.mod declares it.
const ReleaseRepoEnv = "FITNESS_RELEASE_REPO"

// ChecksRepoEnv names the GitHub repo, as owner/name, whose releases hold
// the checks bundle and its release index, else DefaultChecksRepo. The
// actions read both settings from the job's env, which the reusable
// workflows set from the org variables of the same names.
const ChecksRepoEnv = "FITNESS_CHECKS_REPO"

// DefaultReleaseRepo is where the engine's releases live when
// FITNESS_RELEASE_REPO is unset.
const DefaultReleaseRepo = "may-journal/fitness-runner"

// DefaultChecksRepo is where the checks' releases live when
// FITNESS_CHECKS_REPO is unset.
const DefaultChecksRepo = "may-journal/fitness-checks"

// repoPattern is an owner/name GitHub accepts.
var repoPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?/[A-Za-z0-9._-]+$`)

// ReleaseRepo is the repo FITNESS_RELEASE_REPO names, else
// DefaultReleaseRepo. Every download stays on github.com.
func ReleaseRepo() string {
	return repoSetting(ReleaseRepoEnv, DefaultReleaseRepo)
}

// ChecksRepo is the repo FITNESS_CHECKS_REPO names, else DefaultChecksRepo.
func ChecksRepo() string {
	return repoSetting(ChecksRepoEnv, DefaultChecksRepo)
}

// CustomChecksRepo reports whether FITNESS_CHECKS_REPO names a repo other
// than DefaultChecksRepo, whose index no release embeds. GitHub names
// ignore case.
func CustomChecksRepo() bool {
	return !strings.EqualFold(ChecksRepo(), DefaultChecksRepo)
}

// SourceFile is name, a cache file of answers from repo, for today's repo,
// fallback. Another repo's answers get their own file, so two orgs' answers
// never mix in one cache.
func SourceFile(name, repo, fallback string) string {
	if strings.EqualFold(repo, fallback) {
		return name
	}
	base, ext, _ := strings.Cut(name, ".")
	return base + "-" + strings.ToLower(strings.ReplaceAll(repo, "/", "-")) + "." + ext
}

// CheckSources fails when FITNESS_RELEASE_REPO or FITNESS_CHECKS_REPO is
// set but is not an owner/name, naming the setting.
func CheckSources() error {
	for _, name := range []string{ReleaseRepoEnv, ChecksRepoEnv} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" && !validRepo(value) {
			return fmt.Errorf("%s=%q is not a GitHub repo; set it as owner/name, or unset it for the default", name, value)
		}
	}
	return nil
}

// validRepo reports whether value is an owner/name GitHub accepts. A name
// of dots alone would leave the repo's path.
func validRepo(value string) bool {
	_, name, _ := strings.Cut(value, "/")
	return repoPattern.MatchString(value) && strings.Trim(name, ".") != ""
}

// repoSetting is the trimmed value of the variable name, else fallback.
func repoSetting(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
