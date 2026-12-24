// Package distribution installs verified release bundles without a compiler.
//
// # Latest release
//
// The version latest asks the GitHub releases API for the newest release. The
// lookup sends GH_TOKEN, else GITHUB_TOKEN, else what `gh auth token` prints.
// It then counts against that account's rate limit, not the one an address
// shares. GITHUB_API_URL moves the API root, as GitHub jobs set it.
//
// The answer is recorded in the cache as latest-release.json, and for 10
// minutes later runs use it without a lookup. A failed lookup, such as HTTP
// 403 on a rate limit, prints one warning. The install then uses the
// recorded answer or the newest installed version, and fails only with
// neither.
//
// An exact version, as the root action passes, never looks up.
//
// # Cache and versions
//
// Downloads and archive paths are checked in Go. Each cached copy is keyed by
// version, platform and hash. A repair publishes a new copy and switches the
// current pointer atomically, so running checks keep their older copy.
//
// The cache is FITNESS_CACHE_DIR, else fitness under XDG_CACHE_HOME, else
// ~/.cache/fitness. Once a day a run deletes releases unused for 30 days or
// superseded. It never deletes the running engine, its checks or an exact
// pin.
//
// On a self-hosted runner the action gives each job its own cache and names a
// folder in FITNESS_DOWNLOADS_DIR that outlives it. That folder holds each
// download under its SHA-256. A job checks a file before each use, against the
// hash in its attested installer or its own index read. A file no job used for
// 7 days goes.
//
// Offline, the installer runs its cached bundle. The engine then matches
// against the last cached release index, however old.
//
// # Network waits
//
// Each network read first prints the host it asks and how long it waits. The
// latest release lookup and the hash manifest give up after five seconds.
// The bundle download waits up to two minutes and prints its size before it
// starts, because it has no fallback.
package distribution

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// releaseRoot is where the engine's releases live: the repo
// FITNESS_RELEASE_REPO names on github.com, else today's.
func releaseRoot() string {
	return "https://github.com/" + conf.ReleaseRepo() + "/releases"
}

const checksumName = "checksums.txt"

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var binaryPattern = regexp.MustCompile(`^fitness(-[a-z0-9-]+)?$`)

// skillsFolder holds one folder per skill beside the binaries in a bundle. A skill
// file may sit in subfolders and none may start with a dot, so no path escapes.
const skillsFolder = "skills"

var skillFolderPattern = regexp.MustCompile(`^skills/[a-z0-9]+(-[a-z0-9]+)*$`)
var skillPattern = regexp.MustCompile(`^skills/[a-z0-9]+(-[a-z0-9]+)*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)+$`)

// Options separates installer flags from untouched runner arguments.
type Options struct {
	Version      string
	InstallOnly  bool
	GitHubAction bool
	InstallHook  bool
	// WithChecks installs each check the repo pins, beside the engine.
	WithChecks bool
	// PinnedOnly installs checks only when the repo sets checkVersions, so a
	// hook in a repo that pins none reads no network for them.
	PinnedOnly bool
	LinkSkills []string
	// ClaudeSettings are the Claude Code settings files that get the Fitness hooks.
	ClaudeSettings []string
	Args           []string
}

func ParseOptions(args []string, version string, output io.Writer) (Options, error) {
	var options Options
	flags := flag.NewFlagSet("fitness-install", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&options.Version, "version", version, "exact release version, a major such as v1 for its newest release, or explicit latest")
	flags.BoolVar(&options.InstallHook, "install-hook", false, "install a Go pre-commit hook without replacing existing hooks")
	flags.BoolVar(&options.GitHubAction, "github-action", false, "read action inputs and publish action outputs")
	flags.BoolVar(&options.InstallOnly, "install-only", false, "print the installed binary directory without running checks")
	withChecks, pinnedOnly, err := checksMode(os.Getenv("FITNESS_WITH_CHECKS"))
	if err != nil {
		return options, fmt.Errorf("FITNESS_WITH_CHECKS: %w", err)
	}
	options.PinnedOnly = pinnedOnly
	flags.BoolVar(&options.WithChecks, "with-checks", withChecks, "also install the checks .fitnessrc.json pins, from the one verified bundle that holds them; FITNESS_WITH_CHECKS=true sets it, and pinned only where checkVersions is set")
	flags.Func("claude-settings", "add the Fitness hooks to this Claude Code settings file, repeatable, without running checks", func(file string) error {
		options.ClaudeSettings = append(options.ClaudeSettings, file)
		return nil
	})
	flags.Func("link-skills", "link the release skills into this folder, repeatable, without running checks", func(folder string) error {
		options.LinkSkills = append(options.LinkSkills, folder)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return options, err
	}
	options.Args = flags.Args()
	return options, options.validate()

}

func normalizeVersion(version string) (string, error) {
	version = strings.TrimPrefix(strings.TrimPrefix(version, "go/"), "v")
	if !versionPattern.MatchString(version) {
		return "", fmt.Errorf("invalid release version %q", version)
	}
	return version, nil
}

func Platform(system, arch string) (string, error) {
	supported := map[string]bool{"linux-amd64": true, "linux-arm64": true, "darwin-amd64": true, "darwin-arm64": true}
	platform := system + "-" + arch
	if !supported[platform] {
		return "", fmt.Errorf("unsupported platform %s; use Linux or macOS on amd64 or arm64", platform)
	}
	return platform, nil
}

// CacheDir is fitness's cache folder: FITNESS_CACHE_DIR when set, else
// fitness under XDG_CACHE_HOME, else ~/.cache/fitness. Installed bundles
// and the programs built from a repo's Go checks live there.
func CacheDir() (string, error) {
	if path := os.Getenv("FITNESS_CACHE_DIR"); path != "" {
		return filepath.Abs(path)
	}
	if path := os.Getenv("XDG_CACHE_HOME"); path != "" {
		return filepath.Abs(filepath.Join(path, "fitness"))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "fitness"), nil
}

// ParseHashes reads release-time platform=hash pairs injected by the linker.
func ParseHashes(encoded string) map[string]string {
	hashes := map[string]string{}
	for _, pair := range strings.Split(encoded, ",") {
		key, value, ok := strings.Cut(pair, "=")
		if ok {
			hashes[key] = value
		}
	}
	return hashes
}

func (options Options) validate() error {
	if options.InstallOnly && len(options.Args) > 0 {
		return errors.New("install-only does not accept runner arguments")
	}
	if err := options.validateLinkSkills(); err != nil {
		return err
	}
	if options.InstallHook {
		return options.validateHook()
	}
	return nil
}

func (options Options) validateLinkSkills() error {
	if !options.SetsUpAgents() {
		return nil
	}
	if len(options.Args) > 0 || options.otherMode() {
		return errors.New("link-skills does not combine with other modes or runner arguments, and neither does claude-settings")
	}
	return nil
}

// InstallsChecks reports whether the run installs the pinned checks up
// front. It does when asked to, unless it writes a hook, sets up agents, or
// starts an engine that fetches what it needs.
func (options Options) InstallsChecks() bool {
	return options.WithChecks && !options.InstallHook && !options.SetsUpAgents() && !options.FetchesOnDemand()
}

// FetchesOnDemand reports whether the engine this run starts downloads the
// pinned bundle itself, so nothing installs up front. Install-only and the
// GitHub Action still install the bundle for later steps.
func (options Options) FetchesOnDemand() bool {
	return !options.InstallOnly && !options.GitHubAction && suiteArgs(options.Args)
}

// suiteArgs reports whether args start the suite run or a hook, which fetch
// on demand. A --no-builtins run fetches nothing, and other commands may not.
func suiteArgs(args []string) bool {
	if len(args) == 0 {
		return true
	}
	return args[0] == "hook" || strings.HasPrefix(args[0], "-") && args[0] != "--no-builtins"
}

// SkipsChecks reports whether a pinned-only run installs nothing, since the
// repo pins no check.
func (options Options) SkipsChecks() bool {
	return options.PinnedOnly && !repoPins(".")
}

// checksMode reads FITNESS_WITH_CHECKS: true installs every pinned check,
// pinned installs them only where checkVersions is set, and empty is off.
func checksMode(value string) (with, pinnedOnly bool, err error) {
	if value == "pinned" {
		return true, true, nil
	}
	with, err = boolInput(value)
	return with, false, err
}

// repoPins reports whether the repo at root sets checkVersions. An unreadable
// config pins nothing here; the engine reports it.
func repoPins(root string) bool {
	cfg, err := conf.Load(root)
	return err == nil && cfg != nil && len(cfg.CheckVersions) > 0
}

// NeedsChecks reports whether a failed check install fails the run. It does
// for any run installing checks, since the engine has none to fall back on.
func (options Options) NeedsChecks() bool {
	return options.InstallsChecks() && !options.SkipsChecks()
}

// SetsUpAgents reports whether the run links skills or writes Claude hooks
// instead of running checks.
func (options Options) SetsUpAgents() bool {
	return len(options.LinkSkills) > 0 || len(options.ClaudeSettings) > 0
}

func (options Options) otherMode() bool {
	return options.GitHubAction || options.InstallOnly || options.InstallHook
}

func (options Options) validateHook() error {
	if options.InstallOnly || options.GitHubAction {
		return errors.New("install-hook cannot be combined with install-only or github-action")
	}
	return nil
}
