// Command fitness-install fetches verified Fitness binaries and runs them.
//
// It installs a pinned release and runs Fitness without compiling consumer
// code. Release publishing embeds the version and the SHA-256 hashes of the
// platform bundles. CI downloads the native executable and invokes it
// directly, so consumers need no Go compiler.
//
// # Quick start
//
// These steps take a new org to a green run in its first repo, with the
// hooks, a CI run and the bots. Each setting it needs links the doc comment
// that describes it.
//
//  1. Download the installer, as the Download section below shows.
//  2. From the repo's root, run the suite, then `-- init` to install the hooks.
//  3. Add the suite caller below as .github/workflows/fitness.yml.
//  4. Add the router caller below as .github/workflows/fitness-router.yml.
//  5. Give the router a GitHub App of your org, then open a pull request.
//
// Step 2 runs these two commands:
//
//	"$HOME/.local/share/fitness/fitness-install" --version latest
//	"$HOME/.local/share/fitness/fitness-install" --version latest -- init
//
// An org that serves its own engine and checks names its repos with
// FITNESS_RELEASE_REPO and FITNESS_CHECKS_REPO, as org variables. The doc
// comments in go/pkg/conf/sources.go describe both.
//
// The suite caller runs every check and judges each pull request's title and
// body. Its @v1 takes each new 1.x release, which the Stability section of the
// fitness command's doc promises never breaks a user.
//
//	name: Fitness suite
//	on:
//	  pull_request:
//	    types: [opened, edited, reopened, synchronize]
//	permissions:
//	  contents: read
//	  pull-requests: write
//	  issues: read
//	jobs:
//	  fitness:
//	    uses: may-journal/fitness-runner/.github/workflows/ci-reusable.yml@v1
//	    with:
//	      pr-check: true
//
// The router caller judges issues and comments, completes Dependabot's pull
// requests and turns on auto merge:
//
//	name: Fitness router
//	on:
//	  issues:
//	    types: [opened, edited, reopened, closed, labeled]
//	  issue_comment:
//	    types: [created, edited]
//	  pull_request:
//	    types: [opened, edited, reopened, synchronize, ready_for_review]
//	  pull_request_review:
//	    types: [submitted]
//	  pull_request_review_comment:
//	    types: [edited]
//	permissions:
//	  contents: read
//	  issues: write
//	  pull-requests: write
//	  actions: read
//	  checks: read
//	  statuses: read
//	jobs:
//	  router:
//	    uses: may-journal/fitness-runner/.github/workflows/router.yml@v1
//	    secrets:
//	      AUTOMATION_APP_ID: ${{ secrets.AUTOMATION_APP_ID }}
//	      AUTOMATION_APP_KEY: ${{ secrets.AUTOMATION_APP_KEY }}
//	      APPROVER_TOKEN: ${{ secrets.APPROVER_TOKEN }}
//
// The router's jobs that write need a GitHub App of your org, installed on
// the repo:
//
//   - Give it read and write access to contents, issues and pull requests.
//   - Store its ID as AUTOMATION_APP_ID and its private key as
//     AUTOMATION_APP_KEY, as Actions and as Dependabot secrets.
//   - Set the org variable FITNESS_AUTOMATION_BOT to its bot login, such as
//     acme-automation[bot], as go/internal/metadata/bots.go describes.
//   - APPROVER_TOKEN is optional. Without it, a person approves release and
//     dependency pull requests.
//
// .github/SECURITY.md says which job gets which secret, and what the approver
// token may do.
//
// # Usage
//
// Installer flags precede "--"; arguments after it reach Fitness unchanged.
//
//	fitness-install -- markdown-filename-kebab-case --all
//	fitness-install --install-only
//	fitness-install --install-hook -- markdown-filename-kebab-case --all
//	fitness-install --version latest -- --help
//
// Install-only mode prints the directory holding the runner, then the
// installed checks folder when checks were installed. The runner replaces the
// installer process, so check exit codes and signals reach CI.
//
// # Download the Go installer
//
// This setup is for Linux amd64, from any directory. It downloads the newest
// release, which is always in the current major version, v1, and keeps the
// installer under a stable name. It needs gh and shasum, plus Git for file
// checks. The checksums prove the download arrived whole; the GitHub CLI's
// attestation check proves this repo's release workflow published it from a
// tagged commit.
//
//	mkdir -p "$HOME/.local/share/fitness" && cd "$HOME/.local/share/fitness"
//	gh release download --repo may-journal/fitness-runner --pattern 'fitness-install-*-linux-amd64' --pattern checksums.txt --clobber
//	shasum -a 256 -c --ignore-missing checksums.txt
//	gh attestation verify fitness-install-*-linux-amd64 --repo may-journal/fitness-runner --cert-identity-regex '^https://github\.com/may-journal/fitness-runner/\.github/workflows/release\.yml@refs/tags/v' --deny-self-hosted-runners
//	mv fitness-install-*-linux-amd64 fitness-install && chmod +x fitness-install
//
// Releases whose tag predates attestations carry none, so the Fitness action
// runs their installer unproven, as before.
//
// For another host, replace linux-amd64 in the pattern and the file name
// with its platform. Linux uses linux-amd64 or linux-arm64, and
// macOS uses darwin-amd64 on Intel or darwin-arm64 on Apple silicon. These
// are release assets, not files checked into Git.
//
// # Run checks
//
// From the consumer repository root, run one command:
//
//	"$HOME/.local/share/fitness/fitness-install" -- --policy=external --all
//
// The installer fetches a pinned bundle, verifies hashes and archive paths,
// and caches the binaries. Failed downloads, installs or checks return a
// failing exit code.
//
// # Install checks
//
// The engine and the checks install separately, each at its own version.
// --with-checks also installs each check the repo pins in checkVersions, as
// `fitness check-versions` prints.
//
//	"$HOME/.local/share/fitness/fitness-install" --with-checks -- --policy=external --all
//
// The same flag goes before --install-hook, and the action's with-checks
// input sets it for later steps too. FITNESS_WITH_CHECKS=true works like the
// flag. The shared hooks set it to pinned, which installs checks only where
// checkVersions is set.
//
// A suite run or a hook leaves the checks to the engine, unless it passes
// --install-only or --no-builtins or runs as the action.
//
// Every check downloads in one bundle, which checkVersions pins with its
// "*" key. The pin resolves through the fitness-checks release index, and
// an index read is reused for 5 minutes. The archive must match its SHA-256.
//
// The installer hands the engine FITNESS_CHECKS_DIR, a folder linking each
// pinned fitness-check-<name> to the bundle. The engine runs those checks
// in one process. While the index lists no bundle, each check installs from
// its own release.
//
// The engine holds no check but local-branch, so an install that fails
// offline fails the run. A pin with no matching release warns, and that
// check does not run.
//
// # Repo policy
//
// To use external mode in both hooks and CI, commit this .fitnessrc.json in
// the consumer repo:
//
//	{
//	  "policy": "external"
//	}
//
// The installer then runs every check when given no runner flags. Each
// check decides whether it applies, and project checks may need their own
// tools. Use --checks=name,name or a config checks list only to request a
// subset. CLI selection replaces the config list, and empty, unknown or
// duplicate names fail.
//
// A full-suite run includes new checks after an upgrade, while an explicit
// list stays fixed. External mode never infers policy from the Git remote or
// installs hooks by default. The runner keeps org behavior when policy is
// omitted.
//
// # Commit hook
//
// After downloading the installer, run this once from the consumer
// repository root:
//
//	"$HOME/.local/share/fitness/fitness-install" --install-hook -- --policy=external --all
//
// This installs a compiled Go pre-commit executable and its check settings
// into Git's active hook directory. With no commit-msg hook, its
// semantic-commit judges the branch's earlier commits, so a bad subject fails
// the next commit. It refuses to replace existing hooks or their settings.
//
// The hook checks working-tree files, not an isolated staged snapshot. A
// failed check blocks the commit, and CI runs independently of local hooks.
// Teams with a hook manager can invoke the installer through it instead.
//
// # Shared hooks
//
// A hook manager can invoke the installer with "-- hook pre-commit", or
// "-- hook commit-msg" followed by the message file. The verified bundle tools
// go on the child process PATH ahead of the project tools.
//
// # Skills
//
// --link-skills takes a folder, installs the release, links each bundled skill
// into the folder and runs no checks. Repeat the flag for more folders. A
// missing, broken or older-bundle link is written again; a real folder or
// another link stays.
//
// # Install latest
//
// To follow the current release, download the installer for the platform
// with authenticated gh, and check it against checksums.txt with shasum. Keep
// it under a stable name, by default $HOME/.local/share/fitness/fitness-install,
// which FITNESS_INSTALL_DIR moves. Run it from the consumer repo root:
//
//	"${FITNESS_INSTALL_DIR:-$HOME/.local/share/fitness}/fitness-install" --version latest
//
// Each run resolves the latest release online, verifies the bundle and reuses
// its cache. Rerun the download to refresh the installer itself. For offline
// use, save the folder --install-only prints and run its fitness. Upgrade or
// roll back with --version VERSION, as latest is an explicit opt-in.
//
// # Jenkins
//
// A Pipeline from SCM job needs a Linux amd64 agent with gh and shasum. It
// downloads and checks the installer as above, into the workspace's
// @tmp/fitness folder. It then runs the installer in the checkout:
//
//	sh '"$WORKSPACE@tmp/fitness/fitness-install" -- --policy=external --all'
//
// The download stage only calls standard tools, and all installer logic runs
// in Go. Jenkins fails the stage when Fitness returns a failure.
//
// # GitHub Actions
//
// A consumer workflow checks out the repo and uses the root action,
// may-journal/fitness-runner@v1, with policy external. The action downloads
// the native installer, checks its hash and runs it, and findings fail the
// job with error annotations. A check that cannot run, such as one missing its
// tool, adds a notice and an Info line in the summary. Info never fails the job.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// Release publishing embeds the exact version and platform bundle hashes. A
// plain `go install` embeds neither, so installerVersion reads the module
// version Go recorded instead.
var version string
var bundleHashes string

func main() { os.Exit(run(os.Args[1:])) }

// run installs and runs Fitness. Every git, ssh and gh it starts, such as
// `gh auth token`, fails instead of asking for a password.
func run(args []string) int {
	gitx.DisablePrompts(".")
	// An org policy may pin the checks a repo does not, so pinned-only installs them.
	distribution.ReadOrgPolicies(os.Stderr)
	options, err := commandOptions(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return failure(err)
	}
	options, err = distribution.ActionOptions(options)
	if err != nil {
		return failure(err)
	}
	installer, err := newInstaller()
	if err != nil {
		return failure(err)
	}
	return execute(installer, options)
}

// newInstaller is the installer for this run. As the pre-commit framework's
// hook, it skips downloads after a silent lookup like any hook.
func newInstaller() (*distribution.Installer, error) {
	installer, err := distribution.New(installerVersion(), bundleHashes, os.Stderr)
	if err == nil && filepath.Base(os.Args[0]) == "pre-commit" {
		installer.Fills = false
	}
	return installer, err
}

func execute(installer *distribution.Installer, options distribution.Options) int {
	if options.GitHubAction {
		// Kept first, so a job whose own downloads fail still saves the next one this.
		installer.KeepSelf()
	}
	bin, err := installer.Install(context.Background(), options.Version)
	if err != nil {
		return failure(err)
	}
	checks, err := installChecks(installer, bin, options)
	if err != nil && options.NeedsChecks() {
		return failure(err)
	}
	return runInstalled(bin, checks, options)
}

// installChecks installs each check the repo pins when asked, reading the
// pins from the installed engine, and returns their folder.
func installChecks(installer *distribution.Installer, bin string, options distribution.Options) (string, error) {
	if !options.InstallsChecks() || options.SkipsChecks() {
		return "", nil
	}
	var out bytes.Buffer
	err := checkkit.Run(func() *exec.Cmd {
		versions := exec.Command(filepath.Join(bin, "fitness"), "check-versions")
		versions.Stdout, versions.Stderr = &out, os.Stderr
		return versions
	})
	if err != nil {
		return "", fmt.Errorf("fitness check-versions: %w", err)
	}
	pins, err := distribution.ParsePins(out.String())
	if err != nil {
		return "", err
	}
	return installer.InstallChecks(context.Background(), pins)
}

func runInstalled(bin, checks string, options distribution.Options) int {
	if options.InstallHook {
		return installHook(options)
	}
	if options.SetsUpAgents() {
		return setUpAgents(bin, options)
	}
	return runChecks(bin, checks, options)
}

func runChecks(bin, checks string, options distribution.Options) int {
	if options.GitHubAction {
		if err := distribution.WriteActionFiles(bin, checks); err != nil {
			return failure(err)
		}
	}
	if options.InstallOnly {
		fmt.Println(bin)
		if checks != "" {
			fmt.Println(checks)
		}
		report.Outcome("fitness-install", "Verified Fitness binaries installed successfully.")
		return 0
	}
	runner := filepath.Join(bin, "fitness")
	return failure(syscall.Exec(runner, append([]string{runner}, options.Args...), runnerEnvironment(bin, checks)))
}

func setUpAgents(bin string, options distribution.Options) int {
	if len(options.LinkSkills) > 0 {
		if err := distribution.LinkSkills(bin, options.LinkSkills, os.Stdout); err != nil {
			return failure(err)
		}
		report.Outcome("fitness-install", "Linked the Fitness skills successfully.")
	}
	if len(options.ClaudeSettings) > 0 {
		if err := distribution.WriteClaudeSettings(bin, options.ClaudeSettings, os.Stdout); err != nil {
			return failure(err)
		}
		report.Outcome("fitness-install", "Added the Fitness hooks to Claude Code successfully.")
	}
	return 0
}

func failure(err error) int {
	if report.Enabled() {
		report.Error("fitness-install", err)
	} else {
		fmt.Fprintln(os.Stderr, "fitness:", err)
	}
	return 1
}

func commandOptions(args []string) (distribution.Options, error) {
	if filepath.Base(os.Args[0]) == "pre-commit" {
		return distribution.ReadHookOptions()
	}
	return distribution.ParseOptions(args, installerVersion(), os.Stderr)
}

func installHook(options distribution.Options) int {
	if err := distribution.InstallHook(options); err != nil {
		return failure(err)
	}
	fmt.Println("fitness: installed the Go pre-commit hook")
	report.Outcome("fitness-install", "Installed the Go pre-commit hook successfully.")
	return 0
}

// installerVersion is the version release publishing stamped, else the
// released module version a `go install` recorded, such as v1.69.1. A build
// from a checkout or a commit gets latest.
func installerVersion() string {
	if version != "" {
		return version
	}
	// A downloaded module carries its checksum; a checkout's version stamp
	// from git tags does not, so it reads as latest.
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Sum != "" && releaseVersion.MatchString(info.Main.Version) {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "latest"
}

// releaseVersion matches a released module version such as v1.69.1, and not
// (devel) or a pseudo-version.
var releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
