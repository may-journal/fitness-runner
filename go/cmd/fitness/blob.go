package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/metadata"
	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/internal/selection"
	"github.com/may-journal/fitness-runner/go/pkg/bodycheck"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/comments"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/lang"
)

// blobFlag runs every blob-capable check on a text instead of the repo;
// - reads the text from stdin.
//
//fitness:usage --blob <text>
const blobFlag = "--blob"

// asFlag names the path a piped text is judged as, in place of
// checkkit.BlobPath. The checks whose files find that path judge it.
//
//fitness:usage --blob <text> --as <path>
const asFlag = "--as"

// usageExit is the exit code for a command line the runner cannot run.
const usageExit = 2

// blobRequest is a parsed `fitness --blob` command line.
type blobRequest struct {
	text string
	// as is the path the text is judged as, checkkit.BlobPath unless --as
	// names another.
	as     string
	checks []string
	// values holds each --blob value seen; exactly one is valid.
	values []string
	// perfPath is the --json report file, when one is asked for.
	perfPath string
}

// hasBlobFlag reports whether argv asks for blob mode.
func hasBlobFlag(argv []string) bool {
	for _, a := range argv {
		if a == blobFlag || strings.HasPrefix(a, blobFlag+"=") {
			return true
		}
	}
	return false
}

// runBlob runs the blob-capable checks on the text argv names, listing the
// checks that need files as skipped. Beyond the repo's config, it never
// reads repo files, the staged diff, or a PR, so findings come from the text.
func runBlob(argv []string) stageResult {
	req, err := parseBlob(argv, os.Stdin)
	if err != nil {
		report.Error("fitness --blob", err)
		return stageResult{code: usageExit}
	}
	root, suite, err := blobSuite()
	if err != nil {
		report.Error("fitness --blob", err)
		return stageResult{code: 1}
	}
	run, skipped, err := blobChecks(suite, req.checks, req.as)
	if err != nil {
		report.Error("fitness --blob", err)
		return stageResult{code: usageExit}
	}
	return judgeBlob(root, req, run, skipped, blobEnv(run, req.checks != nil))
}

// blobSuite is blobConfig's root and suite. A fetch that failed the run
// instead returns why no pinned check judges the text.
func blobSuite() (string, []string, error) {
	if fetchFatal != nil {
		return "", nil, fmt.Errorf("the checks the repo pins could not be fetched, so none judges the text: %w", fetchFatal)
	}
	root, _, suite, err := blobConfig()
	return root, suite, err
}

// blobConfig returns the suite the repo's config and local checks leave, so a
// text meets the same checks as the repo's files.
func blobConfig() (string, *conf.Config, []string, error) {
	root, err := os.Getwd()
	if err != nil {
		return "", nil, nil, err
	}
	cfg, err := loadConfig(root)
	if err == nil {
		err = loadLocalChecks(cfg, root)
	}
	if err != nil {
		return "", nil, nil, err
	}
	policy, names, err := configuredChecks(cfg)
	if err != nil {
		return "", nil, nil, err
	}
	suite, err := repoChecks(cfg, policy, names)
	return root, cfg, suite, err
}

// configuredChecks is the suite the repo's config selects before its local
// and disabled checks: an external policy's checks list, else every check.
func configuredChecks(cfg *conf.Config) (string, []string, error) {
	var configured []string
	if cfg != nil {
		configured = cfg.LegacyChecks
	}
	policy, names, err := selection.Options{}.Resolve(configPolicy(cfg), configured, "", checkCatalog(), lang.Ignored()...)
	if names == nil {
		names = checkCatalog()
	}
	return policy, names, err
}

// judgeBlob saves the text for --body-file, runs the checks with env, and
// prints the summary naming skipped checks plus any --json report.
func judgeBlob(root string, req blobRequest, checks []resolved, skipped skipGroups, env []string) stageResult {
	file, err := metadata.WriteDocument(req.text, req.as)
	if err != nil {
		report.Error("fitness --blob", err)
		return stageResult{code: 1}
	}
	defer os.Remove(file)
	start := time.Now()
	fmt.Fprintln(os.Stderr, "Running checks:")
	outcomes := runPool(root, checks, []string{"--body-file", file}, env, startStages(time.Now()))
	checks, outcomes, notApplying := applying(checks, outcomes)
	rows, totals := summarize(checks, outcomes, "")
	totals.Ms = time.Since(start).Milliseconds()
	printSummary(rows, totals, breachLine(checks, outcomes, rows))
	found := allFindings(checks, outcomes, rows)
	printJSON(rows, found, totals)
	out := humanOut(totals)
	skipped.list(out)
	listSkipped(out, "does not apply to this text", notApplying)
	perf := perfFor(wantsPerf(req.perfPath), start, checks, outcomes, rows, totals.Ms)
	return stageResult{code: withPerfReport(req.perfPath, perf, finish(rows, found, perf, totals)), perf: perf, rows: rows, found: found}
}

// applying drops the checks that passed inert with zero files, such as
// plan-structure on a PR description, and returns their names.
func applying(checks []resolved, outcomes []outcome) ([]resolved, []outcome, []string) {
	var ran []resolved
	var results []outcome
	var inert []string
	for i, c := range checks {
		if inertOutcome(outcomes[i]) {
			inert = append(inert, c.name)
			continue
		}
		ran, results = append(ran, c), append(results, outcomes[i])
	}
	return ran, results, inert
}

// inertOutcome reports a clean pass that judged no file.
func inertOutcome(o outcome) bool {
	return o.res.Ok && o.res.FilesChecked == 0 && len(o.res.Info) == 0 && !o.timedOut && o.crashed == ""
}

// listSkipped names the skipped checks and why, when there are any.
func listSkipped(out *os.File, why string, names []string) {
	if len(names) > 0 {
		fmt.Fprintf(out, "Skipped (%s): %s\n", why, strings.Join(names, ", "))
	}
}

// parseBlob reads `--blob <text>`, `--blob=<text>`, or `--blob -` (stdin),
// plus an optional `--checks=a,b`, `--json=<file>` and `--as <path>`.
// Anything else, an empty text, or a path outside the repo is a usage error.
func parseBlob(argv []string, stdin io.Reader) (blobRequest, error) {
	var req blobRequest
	for i := 0; i < len(argv); i++ {
		consumed, err := req.take(argv, i)
		if err != nil {
			return req, err
		}
		i += consumed - 1
	}
	if len(req.values) != 1 {
		return req, errors.New("use --blob once")
	}
	if req.as == "" {
		req.as = checkkit.BlobPath
	}
	return withText(req, req.values[0], stdin)
}

// take consumes argv[i] as a --blob value, --checks list, or --json file and
// returns the tokens used; anything else is a usage error.
func (r *blobRequest) take(argv []string, i int) (int, error) {
	if v, consumed, ok := blobValue(argv, i); ok {
		r.values = append(r.values, v)
		return consumed, nil
	}
	if v, consumed, ok := asValue(argv, i); ok {
		return consumed, r.takeAs(v)
	}
	if r.option(argv[i]) {
		return 1, nil
	}
	if argv[i] == blobFlag {
		return 0, errors.New("--blob needs a text, or - to read stdin")
	}
	return 0, fmt.Errorf("--blob runs alone or with --checks=name,name, --json=<file> and --as <path>; remove %q", argv[i])
}

// takeAs takes the first --as path, which must name a file inside the repo
// as a clean relative path.
func (r *blobRequest) takeAs(rel string) error {
	if r.as != "" {
		return errors.New("use --as once")
	}
	if !filepath.IsLocal(rel) || path.Clean(rel) != rel {
		return fmt.Errorf("--as needs a clean path inside the repo, such as x.go; got %q", rel)
	}
	r.as = rel
	return nil
}

// asValue reads `--as=<path>` or `--as <path>` at argv[i], with how
// many tokens it spans.
func asValue(argv []string, i int) (string, int, bool) {
	if v, ok := strings.CutPrefix(argv[i], asFlag+"="); ok {
		return v, 1, true
	}
	if argv[i] == asFlag && i+1 < len(argv) {
		return argv[i+1], 2, true
	}
	return "", 0, false
}

// option takes a first --checks list or --json file, reporting whether arg
// was one.
func (r *blobRequest) option(arg string) bool {
	if list, ok := strings.CutPrefix(arg, "--checks="); ok && r.checks == nil {
		r.checks = strings.Split(list, ",")
		return true
	}
	return r.jsonOption(arg)
}

// jsonOption takes a first --json file, reporting whether arg was one.
func (r *blobRequest) jsonOption(arg string) bool {
	path, ok := strings.CutPrefix(arg, jsonFlag+"=")
	if !ok || path == "" || r.perfPath != "" {
		return false
	}
	r.perfPath = path
	return true
}

// blobValue reads `--blob=<text>` or `--blob <text>` at argv[i], with how
// many tokens it spans.
func blobValue(argv []string, i int) (string, int, bool) {
	if v, ok := strings.CutPrefix(argv[i], blobFlag+"="); ok {
		return v, 1, true
	}
	if argv[i] == blobFlag && textFollows(argv, i) {
		return argv[i+1], 2, true
	}
	return "", 0, false
}

// textFollows reports whether a text follows argv[i]. A next token of
// --checks=…, --json=… or --as means the text was left out; any other
// token, front matter's --- included, is the text.
func textFollows(argv []string, i int) bool {
	if i+1 >= len(argv) || argv[i+1] == asFlag {
		return false
	}
	return !slices.ContainsFunc([]string{"--checks=", jsonFlag + "=", asFlag + "="}, func(prefix string) bool {
		return strings.HasPrefix(argv[i+1], prefix)
	})
}

// withText fills in the text, reading stdin for "-", and rejects an empty
// one.
func withText(req blobRequest, value string, stdin io.Reader) (blobRequest, error) {
	if value == "-" {
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return req, err
		}
		value = string(raw)
	}
	if strings.TrimSpace(value) == "" {
		return req, errors.New("--blob needs a nonempty text")
	}
	req.text = value
	return req, nil
}

// blobChecks resolves the suite or the --checks selection. It splits it into
// the checks that judge a text at path doc and the names of the rest.
func blobChecks(suite, selected []string, doc string) (run []resolved, skipped skipGroups, err error) {
	names, err := blobSelection(suite, selected)
	if err != nil {
		return nil, nil, err
	}
	checks, err := resolveList(names)
	if err == nil {
		err = newEnough(checks)
	}
	if err != nil {
		return nil, nil, err
	}
	checks, outside := byProfile(checks, runProfiles("."))
	run, skipped = splitBlob(checks, doc)
	if len(run) == 0 {
		return nil, nil, noBlobCheck(selected, outside, doc)
	}
	return run, append(outside, skipped...), nil
}

// noBlobCheck says why no check judges a text at doc: the selected checks
// judge none, or the profiles left out the rest.
func noBlobCheck(selected []string, outside skipGroups, doc string) error {
	if selected == nil && len(outside) > 0 {
		return fmt.Errorf("profiles leave out every check that can judge a text at %s", doc)
	}
	return fmt.Errorf("--checks names no check that can judge a text at %s", doc)
}

// splitBlob splits checks into those that judge a text at path doc and the
// skipped rest. A skipped check needs files, requires what a text lacks, or
// has files and exclude patterns that leave doc out.
func splitBlob(checks []resolved, doc string) (run []resolved, skipped skipGroups) {
	for _, c := range checks {
		switch why := blobWhy(c.desc); {
		case !checkkit.JudgesText(c.desc):
			skipped.add("needs files", c.name)
		case why != "":
			skipped.add(why, c.name)
		case !reaches(c.desc, doc):
			skipped.add(noMatchingFiles, c.name)
		default:
			run = append(run, c)
		}
	}
	return run, skipped
}

// reaches reports whether desc's effective patterns let document doc reach
// it. A pattern that does not compile reaches every document, as in a run of
// files, where unhonored names it.
func reaches(desc checkkit.Describe, doc string) bool {
	p, err := checkkit.PatternsOf(desc)
	return err != nil || p.Matches(doc)
}

// blobSelection returns each name to consider once: the checks left by local
// checks and disabledChecks, or a --checks list of only known checks.
func blobSelection(suite, selected []string) ([]string, error) {
	if selected == nil {
		return suite, nil
	}
	catalog := checkCatalog()
	for i, name := range selected {
		if !slices.Contains(catalog, name) || slices.Contains(selected[:i], name) {
			return nil, fmt.Errorf("--checks names an unknown, empty, or repeated check %q", name)
		}
	}
	return selected, nil
}

// blobEnv is the environment blob checks get: no changed or staged files and
// no commit message, so nothing but the text reaches them. Without --checks
// it sets FITNESS_BLOB, so a body check skips text of another kind; a check
// named in --checks always judges the text.
func blobEnv(checks []resolved, chosen bool) []string {
	env := os.Environ()
	for _, name := range []string{changedFilesEnv, checkkit.ScopeFileEnv, checkkit.PackagesEnv, comments.ViewsEnv, "FITNESS_STAGED_FILES", "FITNESS_CTX_MESSAGE", bodycheck.BlobEnv} {
		env = withoutVar(env, name)
	}
	names := make([]string, len(checks))
	for i, c := range checks {
		names[i] = c.name
	}
	env = append(env, "FITNESS_ENABLED_CHECKS="+strings.Join(names, "\n"))
	if chosen {
		return env
	}
	return append(env, bodycheck.BlobEnv+"=1")
}
