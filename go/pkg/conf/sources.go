package conf

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// ReleaseRepoEnv names the GitHub repo, as owner/name, whose releases hold
// the engine an install downloads. Unset, it is DefaultReleaseRepo.
const ReleaseRepoEnv = "FITNESS_RELEASE_REPO"

// ChecksRepoEnv names the GitHub repo, as owner/name, whose releases hold
// the checks bundle and its release index. Unset, it is DefaultChecksRepo.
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
// than DefaultChecksRepo, whose index no release embeds.
func CustomChecksRepo() bool {
	return ChecksRepo() != DefaultChecksRepo
}

// CheckSources fails when FITNESS_RELEASE_REPO or FITNESS_CHECKS_REPO is
// set but is not an owner/name, naming the setting.
func CheckSources() error {
	for _, name := range []string{ReleaseRepoEnv, ChecksRepoEnv} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" && !repoPattern.MatchString(value) {
			return fmt.Errorf("%s=%q is not a GitHub repo; set it as owner/name, or unset it for the default", name, value)
		}
	}
	return nil
}

// repoSetting is the trimmed value of the variable name, else fallback.
func repoSetting(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
