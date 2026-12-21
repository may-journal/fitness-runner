// Command fitness-release builds, publishes, and verifies release assets.
//
// It holds small helpers for bundle hashes, native checks, release promotion
// and release notes. Release Please owns versions, tags and release PRs.
// GoReleaser owns builds, archives, checksums and publication.
//
// # Distribution
//
// Consumers install source with `go install` or download verified static
// binaries from GitHub Releases. Each bundle holds the fitness runner and
// fitness-ci. Every other check ships from fitness-checks, as the split ADR
// (issue 1015) decides.
//
// # Versioning
//
// Release Please owns semantic versions in version.txt. Root tags such as
// v1.0.0 identify binary releases. After verification, a go/v1.0.0 alias
// points at the same commit for the module in go/.
//
// Go consumers pin the major with `@v1`, the newest v1.x.y. Version 2 would
// need a module path migration to /v2. Workflow callers and the action pin
// the major tag too, and get each verified 1.x release with no update PR.
//
// Existing go/v0.date.time tags and their asset URLs remain valid. The root
// action picks the go/v tag for a version starting with 0, else the root tag.
// Entry files under changelog/ record changes and never set release versions.
//
// # Build and release gates
//
// GoReleaser OSS runs from three configs. The bundle config,
// .goreleaser-bundles.yml, builds the bundle for four platforms first (Linux
// and macOS, amd64 and arm64). The tools config, .goreleaser-tools.yml, then
// builds installers with those bundle hashes embedded.
//
// Pull requests use snapshots and test the Linux hosts, Intel and ARM,
// without Go on the consumer PATH. The darwin binaries are cross-compiled and
// not smoke-tested in CI.
//
// A release PR's build names the release version. Once its tests pass, it
// keeps the files under the tree it built. The tag of its merge has that tree
// too, so it publishes those files and builds nothing. Each push to main
// merges main into the release PR, and a tag with no matching run fails.
//
// The publish config, .goreleaser-publish.yml, adds assets to the draft
// release and publishes a prerelease. It runs only while the Release Please
// release is a draft. Retries may replace draft assets, while public releases
// skip publication and rerun checks.
//
// # Release automation
//
// After main CI passes, Release Please groups conventional commits in a
// release PR and owns its version. The push that merges it starts the
// tag-release job in ci.yml, which needs no other job and sets up no Go. It
// creates the draft release and an explicit root v tag at once, and its
// summary records the seconds from merge to tag. The release-pr command links
// each new entry file and the compare view at the PR's head commit, and
// commits nothing.
//
// One release job does the rest, with no Go and no build. While the release is
// a draft, release-notes writes its description from the entry files added
// since the previous tag. GoReleaser publishes the files, and verify-published
// downloads them back to match each hash. Only then is the prerelease promoted
// to latest with its go/v module tag, and the newest moves its major tag.
//
// The workflows use the AUTOMATION_APP_ID and AUTOMATION_APP_KEY secrets. The
// App needs write access to Contents, Pull requests, Issues and Workflows.
// Its token lets tags and PR events start workflows without a manual trigger.
// Release PRs keep normal review, checks and auto-merge rules.
//
// # Build a local snapshot
//
// From the repository root, with GoReleaser OSS installed:
//
//	export FITNESS_VERSION="$(go -C go run ./cmd/fitness-release version --root ..)"
//	goreleaser release --clean --snapshot --skip=publish --config .goreleaser-bundles.yml
//	export FITNESS_BUNDLE_HASHES="$(go -C go run ./cmd/fitness-release bundle-hashes --root ..)"
//	goreleaser release --clean --snapshot --skip=publish --config .goreleaser-tools.yml
//	go -C go run ./cmd/fitness-release assemble --root ..
//
// The bundle pass creates four archives. The tools pass embeds their hashes
// in four installers and builds native verifier tools. The assemble command
// copies the outputs into out and writes metadata for the checks. Verifiers
// remain CI artifacts; consumers only need the installer.
//
// # Generated docs
//
// `go -C go generate ./cmd/fitness` writes the command line into fitness. It
// also fills the marked regions of the llms page, the README and the config
// topic. Edit the usage comment or the Markdown around a region, never the
// region. The generated check fails a stale one.
//
// # Commands
//
// Invoke a helper with `go -C go run ./cmd/fitness-release COMMAND --root ..`.
// Pass --host to bundle-hashes or assemble when only this platform was built,
// as tests/requirements.sh does. A command warns about any flag it does not
// read. Later workflow jobs use the compiled verifier from out instead.
//
//	version          print the version from version.txt
//	tag              print its root v tag
//	checks           write the command line into fitness and the marked
//	                 regions that list commands, checks, topics and config keys
//	bundle-hashes    print archive hashes for installer build flags
//	assemble         gather GoReleaser outputs for native checks
//	smoke            test built assets without public downloads
//	seed             put the bundle archives into FITNESS_CACHE_DIR, so the
//	                 candidate installer runs before they are published
//	verify-download  test published assets on the current host
//	verify-published download every published asset and its checksums,
//	                 retrying a 5xx or dropped connection, and match each
//	                 to the release PR's build
//	record           print asset sizes and install time as JSON
//	verify-tag       match GITHUB_REF_NAME to the version file
//	promote          mark a verified release stable and latest without a
//	                 downgrade
//	release-pr       apply the PR template to the release PR
//	release-notes    write the GITHUB_REF_NAME release description
//	minutes          print each workflow's jobs, billed minutes and median
//	                 job time over the last --days days
//
// # Verification and recovery
//
// The smoke and verify-download commands exercise the installer and a
// compiled commit hook without Go on the consumer PATH. The release PR's CI
// runs smoke and the full suite on the files its tag publishes.
//
// For a failed Release Please job, fix the cause and rerun the CI job. For a
// failed publish or hash check, rerun the Release workflow. Each version keeps
// its existing tag and release.
//
// cspell:ignore releasemeta
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/minutes"
	"github.com/may-journal/fitness-runner/go/internal/release"
	"github.com/may-journal/fitness-runner/go/internal/releasemeta"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/internal/usage"
	"github.com/may-journal/fitness-runner/go/pkg/actions"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == generatedCommand {
		checkGenerated(os.Args[2:])
	}
	os.Exit(command(os.Args[1:]))
}

func command(args []string) int {
	operation := "fitness-release"
	if len(args) > 0 {
		operation += " " + args[0]
	}
	if err := run(args); err != nil {
		reportFailure(operation, err)
		return 1
	}
	report.Outcome(operation, "Completed successfully.")
	return 0
}

func reportFailure(operation string, err error) {
	if report.Enabled() {
		report.Error(operation, err)
	} else {
		fmt.Fprintln(os.Stderr, err)
	}
}

// subcommand is one release command and the flags it reads. Every command
// reads --root; a flag it does not list draws a "not handled" warning.
type subcommand struct {
	flags []string
	run   func(config release.Config, root string) error
}

var commands = map[string]subcommand{
	"bundle-hashes":   {[]string{"root", "host"}, printBundleHashes},
	"assemble":        {[]string{"root", "host"}, func(c release.Config, _ string) error { return c.Assemble() }},
	"promote":         {[]string{"root"}, func(c release.Config, _ string) error { return c.Promote(context.Background()) }},
	"release-pr":      {[]string{"root"}, func(_ release.Config, root string) error { return updateReleasePR(root) }},
	"release-notes":   {[]string{"root"}, func(_ release.Config, root string) error { return publishNotes(root) }},
	"record":          {[]string{"root"}, func(c release.Config, _ string) error { return c.Record(context.Background(), os.Stdout) }},
	"smoke":           {[]string{"root"}, func(c release.Config, _ string) error { return c.Smoke(context.Background(), false) }},
	"verify-download": {[]string{"root"}, func(c release.Config, _ string) error { return c.Smoke(context.Background(), true) }},
	"seed":            {[]string{"root"}, func(c release.Config, _ string) error { return c.Seed() }},
	"verify-published": {[]string{"root"}, func(c release.Config, _ string) error {
		return c.VerifyPublished(context.Background(), os.Stdout)
	}},
	"verify-tag": {[]string{"root"}, func(c release.Config, _ string) error { return verifyTag(c) }},
	"version":    {[]string{"root"}, func(c release.Config, _ string) error { return printVersion(c, "") }},
	"tag":        {[]string{"root"}, func(c release.Config, _ string) error { return printVersion(c, "v") }},
	"checks":     {[]string{"root"}, func(c release.Config, _ string) error { return c.WriteChecks() }},
	"minutes":    {[]string{"root", "days", "org", "repos"}, func(release.Config, string) error { return printMinutes() }},
}

// window is what minutes measures: the last days days of runs in repos, or
// in org's private repos when repos is empty.
var window struct {
	days  int
	org   string
	repos string
}

// printMinutes prints the jobs, billed minutes and median job time of each
// workflow in the window.
func printMinutes() error {
	var repos []string
	for _, r := range strings.Split(window.repos, ",") {
		if r = strings.TrimSpace(r); r != "" {
			repos = append(repos, r)
		}
	}
	return minutes.Print(context.Background(), os.Stdout, window.org, repos, window.days)
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("use bundle-hashes, assemble, smoke, verify-download, verify-tag, promote, release-pr, release-notes, record, minutes, version, tag, checks, verify-published, or seed")
	}
	flags := flag.NewFlagSet("fitness-release", flag.ContinueOnError)
	root := flags.String("root", ".", "repository root")
	host := flags.Bool("host", false, "bundle-hashes and assemble: expect build outputs for this platform only")
	flags.IntVar(&window.days, "days", 4, "minutes: how many days of runs to total")
	flags.StringVar(&window.org, "org", "", "minutes: total the org's private repos")
	flags.StringVar(&window.repos, "repos", "", "minutes: comma-separated owner/repo names to total instead")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	command, err := lookup(args[0], flags)
	if err != nil {
		return err
	}
	config, err := newConfig(*root, *host, command)
	if err != nil {
		return err
	}
	return command.run(config, *root)
}

// lookup finds name and warns about each flag it was given but does not read.
func lookup(name string, flags *flag.FlagSet) (subcommand, error) {
	command, ok := commands[name]
	if !ok {
		return command, fmt.Errorf("unknown release command %q", name)
	}
	usage.WarnUnhandled(os.Stderr, "fitness-release "+name, flags, command.flags)
	return command, nil
}

// newConfig reads the release config, narrowed to this platform with host
// when the command reads --host.
func newConfig(root string, host bool, command subcommand) (release.Config, error) {
	config, err := release.New(root)
	if err != nil || !host || !slices.Contains(command.flags, "host") {
		return config, err
	}
	return config.Host()
}

func printBundleHashes(config release.Config, _ string) error {
	hashes, err := config.BundleHashes()
	if err == nil {
		fmt.Println(hashes)
	}
	return err
}

// verifyTag matches GITHUB_REF_NAME to the version file and, in a workflow
// step, writes the version as the step output version for later jobs.
func verifyTag(config release.Config) error {
	tag := os.Getenv("GITHUB_REF_NAME")
	if err := config.VerifyTag(tag); err != nil || os.Getenv("GITHUB_OUTPUT") == "" {
		return err
	}
	return actions.Step{Outputs: []string{"version"}}.Output("version", strings.TrimPrefix(tag, "v"))
}

func printVersion(config release.Config, prefix string) error {
	version, err := config.Version()
	if err == nil {
		fmt.Println(prefix + version)
	}
	return err
}

func updateReleasePR(root string) error {
	var value struct {
		Number int `json:"number"`
	}
	if err := json.Unmarshal([]byte(os.Getenv("RELEASE_PR")), &value); err != nil {
		return err
	}
	client := releasemeta.Client{Root: root, Repo: os.Getenv("GITHUB_REPOSITORY")}
	return client.UpdateReleasePR(context.Background(), value.Number)
}

// publishNotes writes the description of the release GITHUB_REF_NAME tags
// from the entry files added since the previous release tag.
func publishNotes(root string) error {
	client := releasemeta.Client{Root: root, Repo: os.Getenv("GITHUB_REPOSITORY")}
	return client.PublishNotes(context.Background(), os.Getenv("GITHUB_REF_NAME"))
}
