package checkkit

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// ExitInternal is the exit code of a check that could not judge the repo.
const ExitInternal = 3

// Result is the single JSON object a check prints on stdout.
type Result struct {
	Ok bool `json:"ok"`
	// Errors lists each problem found, one line each.
	Errors []string `json:"errors"`
	// FilesChecked counts the files judged; -1 when the check judged none.
	FilesChecked int `json:"filesChecked"`
	// Info carries notes that never fail a run, such as an internal error.
	Info []string `json:"info,omitempty"`
	// Findings repeats Errors in a shape an agent can act on without parsing
	// prose. It is optional, so a check that sets none still speaks the protocol.
	Findings []Finding `json:"findings,omitempty"`
	// Calls lists each tool call made through Exec or ExecCombined, so the
	// runner can judge the check on its own processor time.
	Calls []Call `json:"calls,omitempty"`
	// UseCases counts the use cases judged, each adding to the time budget.
	UseCases int `json:"useCases,omitempty"`
	// Tests lists each test a test runner ran, read from its tools' output.
	// Their own times are judged instead of the runner's.
	Tests []TestRun `json:"tests,omitempty"`
}

// Finding is one problem a check found.
type Finding struct {
	// File is relative to the repo root, or empty when not in one file.
	File string `json:"file,omitempty"`
	// Line is the 1-based line in File, or 0 when the whole file is meant.
	Line int `json:"line,omitempty"`
	// EndLine is the last line the finding covers, or 0 for only Line.
	EndLine int `json:"endLine,omitempty"`
	// Column is the 1-based column on Line, or 0 when not known.
	Column int `json:"column,omitempty"`
	// Rule names what the check enforces, in dashed words like unknown-word.
	Rule string `json:"rule"`
	// Message says what is wrong, in words a person reads.
	Message string `json:"message"`
	// Fix says what to change so the check passes, when one change does.
	Fix string `json:"fix,omitempty"`
	// Explain prints why the check exists. The entry point fills it in.
	Explain string `json:"explain,omitempty"`
}

// ExplainCommand is the command that prints why check exists.
func ExplainCommand(check string) string {
	return "fitness explain " + check
}

// Found builds a Result from findings, which fails with an error line for each.
func Found(filesChecked int, line func(Finding) string, findings ...Finding) Result {
	if len(findings) == 0 {
		return Pass(filesChecked)
	}
	res := Fail(filesChecked, Lines(line, findings)...)
	res.Findings = findings
	return res
}

// Lines renders each finding as an error line with line.
func Lines(line func(Finding) string, findings []Finding) []string {
	out := make([]string, len(findings))
	for i, f := range findings {
		out[i] = line(f)
	}
	return out
}

// The scopes a check declares: what it reads when it judges a repo.
//
// Deprecated: name what a check reads in Files and what else it needs in
// Requires; Effective maps each scope.
const (
	// ScopeFiles judges the repo's tracked files.
	ScopeFiles = "files"
	// ScopeBlob judges one text it is given, such as an issue or PR body.
	ScopeBlob = "blob"
	// ScopeGit judges commit messages and the branch's history.
	ScopeGit = "git"
	// ScopeGitHub judges the branch's live GitHub metadata.
	ScopeGitHub = "github"
)

// The stages a check declares: which total times it. No check has a time
// limit of its own; a stage's total bounds its checks together.
const (
	// StageFast is the default, for every ordinary check.
	StageFast = "fast"
	// StageTests holds the test runners, which take minutes.
	StageTests = "tests"
)

// FastTotal bounds the wall time of a run's fast checks together. A run past
// it stops what still runs, fails, and names the slowest checks.
const FastTotal = 60 * time.Second

// TestsTotal bounds the wall time of a run's test runners together. It is 1.5
// times the 300s go-test-coverage takes on a large repo.
const TestsTotal = 450 * time.Second

// StageOf is the stage d declares, StageFast when it declares none.
func StageOf(d Describe) string {
	if d.Stage == StageTests {
		return StageTests
	}
	return StageFast
}

// Describe is the metadata a check prints for `--describe`.
type Describe struct {
	Name string `json:"name"`
	// Summary says in one line what the check enforces. A built-in check
	// leaves it empty and gets its package comment's first sentence.
	Summary string `json:"summary,omitempty"`
	// Scope is one of the Scope constants: what the check reads.
	//
	// Deprecated: set Files and Requires; Effective maps Scope onto them.
	Scope string `json:"scope,omitempty"`
	// Stage is StageTests for a test runner, else empty or StageFast.
	Stage string `json:"stage,omitempty"`
	// ContextInlineArg names a flag, such as --message, whose value the
	// runner moves from argv into FITNESS_CTX_MESSAGE.
	ContextInlineArg string `json:"contextInlineArg,omitempty"`
	// Blob marks a check that judges a text given with `--body-file`.
	//
	// Deprecated: set Files to find the body paths, such as PullBodyPath.
	Blob bool `json:"blob,omitempty"`
	// Tests marks a check of requirement tests, so a run shares one scan.
	Tests bool `json:"tests,omitempty"`
	// Files is an RE2 pattern searched in each repo-relative or virtual path,
	// such as PullBodyPath, as pre-commit's `files` is; empty matches every
	// path. A scoped run skips the check when no document it judges matches.
	Files string `json:"files,omitempty"`
	// Exclude is an RE2 pattern for paths that never reach the check.
	Exclude string `json:"exclude,omitempty"`
	// Needs is an RE2 pattern a tracked file must match for the check to apply.
	Needs string `json:"needs,omitempty"`
	// Requires lists what else the check needs; a run lacking one skips it.
	Requires []Requirement `json:"requires,omitempty"`
	// MinFitness is the oldest release, as major.minor.patch, that runs it.
	MinFitness string `json:"minFitness,omitempty"`
	// Protocol is the protocol version the check speaks; unset, it is 1.
	Protocol int `json:"protocol,omitempty"`
	// Config lists the top-level .fitnessrc.json keys the check reads.
	Config []ConfigKey `json:"config,omitempty"`
	// Profile is ProfileUniversal, the default, or ProfileLocal.
	Profile string `json:"profile,omitempty"`
}

// The profiles a check declares. A repo's profiles key picks which run.
const (
	// ProfileUniversal holds the checks any repo can adopt as they are.
	ProfileUniversal = "universal"
	// ProfileLocal holds the checks that judge one org's own conventions. Set
	// MinFitness too, since an engine without this name skips such a check
	// wherever profiles is set.
	ProfileLocal = "local"
	// ProfileHouse is the old name of ProfileLocal, and means the same.
	//
	// Deprecated: use ProfileLocal.
	ProfileHouse = "house"
)

// ProfileOf is d's profile, with the default and the old name resolved.
func ProfileOf(d Describe) string {
	switch d.Profile {
	case "":
		return ProfileUniversal
	case ProfileHouse:
		return ProfileLocal
	}
	return d.Profile
}

// ConfigKey is one config key a check or engine section declares.
type ConfigKey struct {
	// Path is the key's dotted JSON path, such as proseBudget.maxWords.
	Path string `json:"key"`
	// Type is the key's JSON type, such as string or integer.
	Type string `json:"type"`
	// Items is the JSON type of an array's items.
	Items string `json:"items,omitempty"`
	// Values is the JSON type of a map's values, whose keys are free names.
	Values string `json:"values,omitempty"`
	// Enum lists the values a string key accepts, from its enum tag.
	Enum []string `json:"enum,omitempty"`
	// Description is the doc comment on the key's Go field.
	Description string `json:"description"`
	// Default is the value the key takes when unset, or nil for none.
	Default any `json:"default,omitempty"`
	// Keys are an object's own keys.
	Keys []ConfigKey `json:"keys,omitempty"`
}

// Check is one check implementation: its metadata and run function.
type Check struct {
	Describe Describe
	// Run judges the repo at root. An error means it could not judge, which
	// is reported as info with exit 3, never as a finding.
	Run func(root string, args []string) (Result, error)
}

// Info builds a passing Result that carries info notes.
func Info(filesChecked int, msgs ...string) Result {
	return Result{Ok: true, Errors: []string{}, FilesChecked: filesChecked, Info: msgs}
}

// Pass builds a passing Result.
func Pass(filesChecked int) Result {
	return Result{Ok: true, Errors: []string{}, FilesChecked: filesChecked}
}

// Fail builds a failing Result.
func Fail(filesChecked int, errors ...string) Result {
	return Result{Ok: false, Errors: errors, FilesChecked: filesChecked}
}

// StagedFiles returns the staged paths the runner provided (may be empty).
func StagedFiles() []string {
	return splitLines(os.Getenv("FITNESS_STAGED_FILES"))
}

// ScopeFileEnv names the file that lists the paths under a `fitness --dir`
// folder, since a folder can list more than one variable holds.
const ScopeFileEnv = "FITNESS_SCOPE_FILE"

// ChangedFiles returns the paths the runner scoped this run to, or nil when
// the run is unscoped and every file is judged.
func ChangedFiles() []string {
	if changed := DiffFiles(); changed != nil {
		return changed
	}
	return scopeFiles()
}

// DiffFiles returns the paths a commit or pull request changes, or nil when
// the run changes nothing, so pairing checks judge no pairs.
func DiffFiles() []string {
	return splitLines(os.Getenv("FITNESS_CHANGED_FILES"))
}

func scopeFiles() []string {
	path := os.Getenv(ScopeFileEnv)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return splitLines(string(data))
}

// PackagesEnv lists, one per line, the package roots the packages key of
// .fitnessrc.json matches. The runner leaves it unset when the key is unset.
const PackagesEnv = "FITNESS_PACKAGES"

// PackageRoots returns the run's repo-relative package roots, sorted. Without a
// packages key the repo root, ".", is the only one.
func PackageRoots() []string {
	if roots := splitLines(os.Getenv(PackagesEnv)); roots != nil {
		return roots
	}
	return []string{"."}
}

// EnabledChecks returns the enabled check names for this run, in order.
func EnabledChecks() []string {
	return splitLines(os.Getenv("FITNESS_ENABLED_CHECKS"))
}

// CtxMessage returns the inline commit message and whether one was given.
func CtxMessage() (string, bool) {
	return os.LookupEnv("FITNESS_CTX_MESSAGE")
}

func splitLines(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

var documented string

// Document sets the summary --describe prints when the check declares none,
// which the runner takes from the check's package comment.
func Document(summary string) {
	documented = summary
}

// capturing takes Main's Check while CheckOf runs, so no process starts.
var capturing func(Check)

// DescribeOf is CheckOf for a caller that needs only the Describe.
func DescribeOf(main func()) (d Describe, ok bool) {
	c, ok := CheckOf(main)
	return c.Describe, ok
}

// CheckOf returns the Check main hands Main without running it, or ok false
// when main never reached Main. Calls must not overlap.
func CheckOf(main func()) (c Check, ok bool) {
	capturing = func(got Check) { c, ok = got, true }
	defer func() { capturing = nil }()
	main()
	return c, ok
}

// RunCheck runs c in this process and returns its Result and exit code. It lists
// no Calls, since checks in one process share them.
func RunCheck(c Check, root string, args []string) (Result, int) {
	recordTestsOf(c)
	result, err := safeRun(c, root, args)
	if err != nil {
		return Info(-1, err.Error()), ExitInternal
	}
	result = withTests(c, withExplain(result, c.Describe.Name))
	if result.Errors == nil {
		result.Errors = []string{}
	}
	if result.Ok {
		return result, 0
	}
	return result, 1
}

// Main is the entry point every check binary delegates to.
func Main(c Check) {
	if capturing != nil {
		capturing(c)
		return
	}
	shareCPUs()
	os.Exit(runMain(c, os.Args[1:], os.Stdout))
}

func runMain(c Check, argv []string, stdout *os.File) int {
	root, args, describe := parseArgs(argv)
	recordCalls()
	enc := json.NewEncoder(stdout)
	if describe {
		d := c.Describe
		if d.Summary == "" {
			d.Summary = documented
		}
		d.Protocol = ProtocolOf(d)
		_ = enc.Encode(d)
		return 0
	}
	if root == "" {
		root = mustGetwd()
	}
	recordTestsOf(c)
	result, err := safeRun(c, root, args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", c.Describe.Name, err)
		failed := Info(-1, err.Error())
		failed.Calls = Calls()
		_ = enc.Encode(failed)
		return ExitInternal
	}
	return emitResult(enc, withTests(c, withExplain(result, c.Describe.Name)))
}

func withExplain(result Result, check string) Result {
	for i := range result.Findings {
		if result.Findings[i].Explain == "" {
			result.Findings[i].Explain = ExplainCommand(check)
		}
	}
	return result
}

func safeRun(c Check, root string, args []string) (result Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = Internal(fmt.Errorf("check panicked: %v", r))
		}
	}()
	return c.Run(root, args)
}

func emitResult(enc *json.Encoder, result Result) int {
	if result.Errors == nil {
		result.Errors = []string{}
	}
	result.Calls = Calls()
	_ = enc.Encode(result)
	if result.Ok {
		return 0
	}
	return 1
}

// parseArgs passes all but --root and --describe through to the check in order.
func parseArgs(argv []string) (root string, args []string, describe bool) {
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "--describe" {
			describe = true
			continue
		}
		if value, consumed, ok := rootFlagValue(argv, i); ok {
			root = value
			i += consumed - 1
			continue
		}
		args = append(args, a)
	}
	return root, args, describe
}

// rootFlagValue reads a --root flag in either form; consumed is its span.
func rootFlagValue(argv []string, i int) (value string, consumed int, ok bool) {
	a := argv[i]
	if a == "--root" && i+1 < len(argv) {
		return argv[i+1], 2, true
	}
	if strings.HasPrefix(a, "--root=") {
		return strings.TrimPrefix(a, "--root="), 1, true
	}
	return "", 0, false
}

func mustGetwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}
