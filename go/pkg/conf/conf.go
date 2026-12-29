// Package conf loads the repository's .fitnessrc.json, giving each check a typed section for its own keys.
//
// A check lists the keys it reads in the config field of its `--describe`
// line, which KeysOf builds from its options struct. One check owns each key,
// so two that declare one fail `fitness config`.
package conf

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Config is the shape of .fitnessrc.json, the optional file at a repo's
// root that tunes which checks run and how strictly they judge. A check's own
// keys are in `fitness explain <check>`, and an org's fitness-policy.json may
// set some for every repo, as conf.Policy tells.
type Config struct {
	// Policy selects org or external use; both default to all checks.
	// External lets a repo pick, replace, and turn off checks; org runs every
	// check as the shared bar.
	Policy string `json:"policy" enum:"org,external"`
	// LegacyChecks optionally selects checks in external mode, which org ignores.
	LegacyChecks []string `json:"checks"`
	// LocalChecks names a repo directory of the repo's own check programs,
	// searched before the bundled ones, as ADR 0009 describes.
	LocalChecks string `json:"localChecks"`
	// DisabledChecks names checks external policy leaves out and org policy
	// refuses, as ADR 0009 describes.
	DisabledChecks []string `json:"disabledChecks"`
	// RequiredChecks names checks whose internal error fails the run instead
	// of showing info, under either policy; `--require` adds to them.
	RequiredChecks []string `json:"requiredChecks"`
	// Profiles lists the profiles a run runs under either policy, universal or
	// local (once named house). A check outside them shows as skipped, and
	// unset, every profile runs.
	Profiles []string `json:"profiles"`
	// CheckVersions pins the bundle of every check under "*", to a release
	// such as v1.2.3 or a major such as v1. Once the release index lists a
	// bundle, a pin of one check fails.
	CheckVersions map[string]string `json:"checkVersions"`
	// EngineVersion pins the engine the git hooks install: latest, the
	// default, or a major such as v1, or an exact release such as v1.2.3. A
	// new release reaches the hooks only once the pin allows it, and a major pin
	// needs an installer from this release on.
	EngineVersion string `json:"engineVersion"`
	// Bundles names check bundles, each by `repo`, the owner/name that releases
	// it, and `version`, an exact one such as v1.2.3. Each bundle's checks run in one
	// process, and a bundle check stands in for a pinned one of its name.
	Bundles []Bundle `json:"bundles"`
	// PlanApprovers lists the GitHub logins whose comment saying approve
	// approves a Plan for the pre-push gate, never a bot or the pusher. Unset,
	// the repo's owner and its org's members may approve.
	PlanApprovers []string `json:"planApprovers"`
	// AgentAccounts lists the GitHub accounts your agents write as. It lets them
	// comment on a PR only to answer a person, and unset or empty, that rule is off.
	AgentAccounts Logins `json:"agentAccounts"`
	// ScopedPullRequests true skips a pull request's full scan, for a huge
	// repo. A push to main still scans every file.
	ScopedPullRequests bool `json:"scopedPullRequests"`
	// Packages lists globs, such as "cmd/*", that name a monorepo's package
	// folders, or "." for the root, so each check judges every package alone.
	// Unset, the root is the one package, and a glob matching no folder fails.
	Packages []string `json:"packages"`
	// BudgetMode is what a local run does past a budget: warn names it, fail
	// turns the run red and off says nothing. CI only ever warns.
	BudgetMode string `json:"budgetMode" enum:"warn,fail,off"`
	// FirstUseCaseMs is the time budget, in milliseconds, of a check or test
	// with one use case.
	FirstUseCaseMs int `json:"firstUseCaseMs"`
	// UseCaseScalePct is the percent of firstUseCaseMs each use case after
	// the first adds to a budget.
	UseCaseScalePct int `json:"useCaseScalePct"`
	// PerfRuns is how many runs each side of the pull request speed job
	// takes, by turns, for the perf-vs-main check to compare.
	PerfRuns int `json:"perfRuns"`
	// HookLog holds the keys of the Claude hook log, which `fitness
	// claude-hook` writes and `fitness docs hook-log` describes. A number at
	// zero or less takes its default.
	HookLog HookLog `json:"hookLog"`
	// BugSet holds the keys of scripts/bug-set.sh, which scores fitness
	// against the repo's past bugs.
	BugSet BugSet `json:"bugSet"`
	// Share holds the keys of `fitness share`, which offers one of the repo's
	// own checks to every repo.
	Share Share `json:"share"`
	// warnings is what Warnings returns, which Load fills.
	warnings []string
}

// Warnings says what to rename for each deprecated name the config or its
// org policy uses, or none for a nil config. The engine prints them.
func (c *Config) Warnings() []string {
	if c == nil {
		return nil
	}
	return c.warnings
}

// AgentAccountsOf lists the accounts a config says agents write as, or none
// for a nil config.
func (c *Config) AgentAccountsOf() Logins {
	if c == nil {
		return nil
	}
	return c.AgentAccounts
}

// HookLog holds the hookLog keys of a repo's config, which place the Claude
// hook log and tune how it counts. A number unset or at zero or less takes
// its default.
type HookLog struct {
	// Folder holds the log, and unset it is the fitness cache folder:
	// $FITNESS_CACHE_DIR, else fitness in $XDG_CACHE_HOME or ~/.cache. A
	// leading ~/ starts at the home folder, and a relative path at the repo.
	Folder string `json:"folder"`
	// RotateBytes is the size past which the log moves to its .old file and
	// starts again.
	RotateBytes int `json:"rotateBytes"`
	// ErrorBytes caps the bytes of a run's error one log line keeps.
	ErrorBytes int `json:"errorBytes"`
	// CharsPerToken is how many characters of a block message the log
	// counts as one token, rounding up.
	CharsPerToken int `json:"charsPerToken"`
	// WaitCommands lists the commands whose time counts as waiting on
	// GitHub, and an empty list counts no wait. A command matches when one
	// part of it, between pipes and separators, holds an entry's words in order.
	WaitCommands []string `json:"waitCommands"`
	// CostDays is how many days of sessions `fitness hook-cost` reads,
	// unless its --days flag says otherwise.
	CostDays int `json:"costDays"`
	// Prices holds what a million tokens of each kind cost in US dollars,
	// which `fitness hook-cost` prices each check in. Unset, it shows tokens.
	Prices TokenPrices `json:"prices"`
}

// TokenPrices holds what a million tokens of each kind cost in US dollars,
// as the model's price list says. A kind unset costs nothing.
type TokenPrices struct {
	// Input prices the input tokens no cache holds.
	Input float64 `json:"input"`
	// CacheCreation prices the input tokens written to the cache.
	CacheCreation float64 `json:"cacheCreation"`
	// CacheRead prices the input tokens read from the cache.
	CacheRead float64 `json:"cacheRead"`
	// Output prices the tokens the model wrote.
	Output float64 `json:"output"`
}

// Bundle is one check bundle a repo names: the repo whose releases hold it,
// and its version. A private repo's bundle downloads with the run's GitHub
// token.
type Bundle struct {
	// Repo is the owner/name of the GitHub repo whose releases hold the
	// bundle.
	Repo string `json:"repo"`
	// Version is the bundle's exact release, such as v1.2.3.
	Version string `json:"version"`
}

// BundlesOf lists the bundles a config names, or none for a nil config.
func (c *Config) BundlesOf() []Bundle {
	if c == nil {
		return nil
	}
	return c.Bundles
}

// BugSet holds the bugSet keys of a repo's config.
type BugSet struct {
	// Enabled false turns the repo's bug set off, so scripts/bug-set.sh
	// stops and says how to turn it on. Unset, it is on.
	Enabled bool `json:"enabled"`
}

// Share holds the share keys of a repo's config.
type Share struct {
	// Fork is your fork of the checks repo, as owner/name, and the only repo
	// `fitness share <check>` pushes to. It is read from the default branch on
	// GitHub, and unset, nothing is ever sent.
	Fork string `json:"fork"`
}

// The values of budgetMode.
const (
	BudgetWarn = "warn"
	BudgetFail = "fail"
	BudgetOff  = "off"
)

// FileName is the config file the runner reads at the repo root.
const FileName = ".fitnessrc.json"

// source is this file, whose doc comments describe each key of Config.
//
//go:embed conf.go
var source []byte

// Defaults holds the value each Config key takes when the config file
// leaves it unset.
var Defaults = func() Config {
	var c Config
	c.Policy = "org"
	c.BudgetMode = BudgetWarn
	c.FirstUseCaseMs = 1000
	c.UseCaseScalePct = 10
	c.PerfRuns = 5
	c.HookLog = HookLog{RotateBytes: 4 << 20, ErrorBytes: 2000, CharsPerToken: 4,
		WaitCommands: []string{"gh run watch", "gh pr checks --watch"}, CostDays: 7}
	c.BugSet.Enabled = true
	return c
}()

// configSection is Config's registered keys, which Load reads.
var configSection = Register[Config](Defaults, source)

// Load reads root's config with its org policy beside it, or (nil, nil)
// without either, so the caller falls back to defaults. An old exclusion
// key, an unknown budgetMode, or a repo key that loosens the policy
// is an error naming each one.
func Load(root string) (*Config, error) {
	cfg, err := configSection.Load(root)
	if err == nil {
		err = budgetModeErr(cfg)
	}
	if err != nil {
		return nil, err
	}
	cfg.renameProfiles()
	policy, err := OrgPolicy(root)
	if err != nil || policy == nil {
		return cfg, err
	}
	return policy.apply(cfg)
}

// budgetModeErr is an error naming a budgetMode cfg sets that Load does not
// know, else nil, as for a nil config.
func budgetModeErr(cfg *Config) error {
	if cfg == nil || slices.Contains([]string{"", BudgetWarn, BudgetFail, BudgetOff}, cfg.BudgetMode) {
		return nil
	}
	return fmt.Errorf("%s sets budgetMode to %q; use %s, %s or %s", FileName, cfg.BudgetMode, BudgetWarn, BudgetFail, BudgetOff)
}

// Load reads root's config into a T, which holds the keys a caller owns,
// such as a language module's options. It returns (nil, nil) without a
// config file, and an error for a retired exclusion key.
func (*Section[T]) Load(root string) (*T, error) {
	raw, err := os.ReadFile(filepath.Join(root, FileName))
	if err != nil {
		return nil, ignoreMissing(err)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", FileName, err)
	}
	if retired := retiredKeys(raw); len(retired) > 0 {
		return nil, fmt.Errorf("%s sets %s; every check now judges every tracked file, so remove %s and fix the findings instead",
			FileName, strings.Join(retired, ", "), pronoun(len(retired)))
	}
	return &v, nil
}

// ignoreMissing is err, or nil when it says the config file does not exist.
func ignoreMissing(err error) error {
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// retiredKeys names the exclusion keys raw still sets, in a fixed order:
// top-level ignore and skipTheseDirectories, then proseBudget.exempt.
func retiredKeys(raw []byte) []string {
	var top struct {
		Ignore      json.RawMessage `json:"ignore"`
		SkipDirs    json.RawMessage `json:"skipTheseDirectories"`
		ProseBudget struct {
			Exempt json.RawMessage `json:"exempt"`
		} `json:"proseBudget"`
	}
	_ = json.Unmarshal(raw, &top) // raw already parsed as a Config
	var names []string
	for _, k := range []struct {
		name string
		val  json.RawMessage
	}{
		{"ignore", top.Ignore},
		{"skipTheseDirectories", top.SkipDirs},
		{"proseBudget.exempt", top.ProseBudget.Exempt},
	} {
		if k.val != nil {
			names = append(names, `"`+k.name+`"`)
		}
	}
	return names
}

// pronoun picks "it" or "them" for the retired-key error.
func pronoun(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// Speed holds the speed keys of root's config. A key unset, or a number at
// zero or less, takes its default.
func Speed(root string) (Config, error) {
	cfg, err := Load(root)
	if err != nil {
		return Defaults, err
	}
	speed := Defaults
	if cfg == nil {
		return speed, nil
	}
	speed.BudgetMode = cmp.Or(cfg.BudgetMode, speed.BudgetMode)
	speed.FirstUseCaseMs = positive(cfg.FirstUseCaseMs, speed.FirstUseCaseMs)
	speed.UseCaseScalePct = positive(cfg.UseCaseScalePct, speed.UseCaseScalePct)
	speed.PerfRuns = positive(cfg.PerfRuns, speed.PerfRuns)
	return speed, nil
}

// positive is v, or fallback when v is not above zero.
func positive(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

// HookLogOf holds the hookLog keys of root's config, each unset key at its
// default. A root with no config, or "", takes every default.
func HookLogOf(root string) (HookLog, error) {
	def := Defaults.HookLog
	if root == "" {
		return def, nil
	}
	cfg, err := Load(root)
	if err != nil || cfg == nil {
		return def, err
	}
	got := cfg.HookLog
	got.RotateBytes = positive(got.RotateBytes, def.RotateBytes)
	got.ErrorBytes = positive(got.ErrorBytes, def.ErrorBytes)
	got.CharsPerToken = positive(got.CharsPerToken, def.CharsPerToken)
	got.CostDays = positive(got.CostDays, def.CostDays)
	if got.WaitCommands == nil {
		got.WaitCommands = def.WaitCommands
	}
	return got, nil
}

// BugSetOn reports whether root's config leaves the repo's bug set on, as it
// is unless the file sets bugSet.enabled to false.
func BugSetOn(root string) (bool, error) {
	cfg, err := Load(root)
	if err != nil || cfg == nil {
		return err == nil, err
	}
	enabled, err := bugSetEnabled(root)
	if err != nil {
		return false, err
	}
	return enabled == nil || *enabled, nil
}

// bugSetEnabled is the bugSet.enabled of root's file, or nil when it sets
// none or is missing, as beside an org policy alone.
func bugSetEnabled(root string) (*bool, error) {
	raw, err := os.ReadFile(filepath.Join(root, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var set struct {
		BugSet struct {
			Enabled *bool `json:"enabled"`
		} `json:"bugSet"`
	}
	_ = json.Unmarshal(raw, &set) // raw already parsed as a Config
	return set.BugSet.Enabled, err
}
