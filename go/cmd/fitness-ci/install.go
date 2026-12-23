// cspell:ignore GOPRIVATE

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/boxes"
	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/actions"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

func init() {
	register("index-key", "Name the checks cache keys base, index and job from the bundle versions the release index lists, else its SHA-256; an unread index keys on the embedded one, else names none.", []string{"base", "index", "job"}, indexKey)
	register("set-key", "Name the key the checks set saves under, first dropping each program an older index's set holds that this run did not link.", []string{"key"}, setKey)
	register("install-source", "Build fitness from the source ref given and put it on PATH, building a merged PR's merge commit when its head is gone.", nil, installSource)
	register("report-action-outcome", "Annotate a failed installation nobody annotated, and write the Fitness action's outcome to the job summary.", nil, reportActionOutcome)
	register("draw-box-diagram", "Draw the box diagram from the performance record with the fitness program in FITNESS, when fitness wrote one.", nil, drawBoxDiagram)
	register("draw-findings-pages", "Draw a findings page into the reports for each check the performance record says failed, with the fitness program in FITNESS.", nil, drawFindingsPages)
	register("report-outcome", "Annotate a failure fitness did not annotate, and link the complete reports at REPORTS_URL.", nil, reportOutcome)
}

// sourceModule is every command of the release repo, as a source build
// installs it. FITNESS_RELEASE_REPO names that repo.
func sourceModule() string {
	return "github.com/" + conf.ReleaseRepo() + "/go/cmd/..."
}

// goDirect has go fetch the modules of the release and checks repos' owners
// straight from GitHub. Go's proxy caches a 404 for a commit pushed seconds
// ago, so reruns would fail too.
func goDirect() actions.Call {
	return actions.Call{Env: []string{"GOPRIVATE=" + privateModules(env("GOPRIVATE"))}}
}

// privateModules is the GOPRIVATE list set, plus the owner of the release
// repo and of the checks repo, each once.
func privateModules(set string) string {
	list := strings.FieldsFunc(set, func(r rune) bool { return r == ',' })
	for _, repo := range []string{conf.ReleaseRepo(), conf.ChecksRepo()} {
		owner, _, _ := strings.Cut(repo, "/")
		if module := "github.com/" + owner; !slices.Contains(list, module) {
			list = append(list, module)
		}
	}
	return strings.Join(list, ",")
}

// readCheckIndex reads the release index. Publishing deletes the index
// before it uploads the new one, so a read in that gap gets a 404 and tries
// again.
func readCheckIndex() ([]byte, error) {
	var index []byte
	err := checkkit.Retry(context.Background(), "the release index read", func() (bool, error) {
		var err error
		index, err = actions.Call{}.Raw("curl", "-fsSL", "--retry", "3", distribution.CheckIndexURL())
		return true, err
	})
	return index, err
}

func indexKey(step actions.Step, _ []string) error {
	if err := conf.CheckSources(); err != nil {
		return err
	}
	index, err := readCheckIndex()
	if err != nil {
		// The release embeds the index as GitHub served it, so its key names
		// the sets that index's runs saved.
		index = distribution.EmbeddedIndex()
		if index == nil {
			actions.Warning("Could not read the release index, and this build embeds none, so the checks cache is not restored.")
			return nil
		}
		actions.Warning("Could not read the release index, so the checks cache keys on the index this release embeds.")
	}
	base := "fitness-checks-" + env("RUNNER_OS") + "-" + env("RUNNER_ARCH") + "-"
	key := base + indexName(index) + "-"
	return writeAll(step, "base", base, "index", key, "job", key+env("GITHUB_JOB")+"-")
}

// indexName names the bundle versions the release index lists, so the cache
// keys the bundle by version. With no bundle listed, it is the SHA-256.
func indexName(index []byte) string {
	if name := distribution.BundleKey(index); name != "" {
		return name
	}
	sum := sha256.Sum256(index)
	return hex.EncodeToString(sum[:])
}

// fitnessCache is the folder fitness caches checks in.
func fitnessCache() string {
	if xdg := env("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "fitness")
	}
	return filepath.Join(env("HOME"), ".cache", "fitness")
}

func setKey(step actions.Step, _ []string) error {
	cache := fitnessCache()
	checks := filepath.Join(cache, "checks")
	if info, err := os.Stat(checks); err != nil || !info.IsDir() {
		return nil
	}
	// A set restored from an older index drops each program this run did not
	// link, so old versions leave the cache.
	if staleSet() {
		pruneUnlinked(checks, filepath.Join(cache, "check-sets"))
	}
	programs := programList(checks)
	if programs == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(programs + "\n"))
	return step.Output("key", env("FITNESS_JOB_KEY")+hex.EncodeToString(sum[:])[:16])
}

// staleSet reports whether the job restored no checks set, or one from
// another release index.
func staleSet() bool {
	restored := env("FITNESS_RESTORED_KEY")
	return restored == "" || !strings.HasPrefix(restored, env("FITNESS_INDEX_KEY"))
}

// pruneUnlinked removes each program folder under checks that no link under
// sets points into.
func pruneUnlinked(checks, sets string) {
	used := map[string]bool{}
	_ = filepath.WalkDir(sets, func(path string, d fs.DirEntry, err error) error {
		if target, linkErr := os.Readlink(path); err == nil && linkErr == nil {
			used[filepath.Dir(filepath.Clean(target))] = true
		}
		return nil
	})
	dirs, _ := filepath.Glob(filepath.Join(checks, "*"))
	for _, dir := range dirs {
		if !used[filepath.Clean(dir)] {
			_ = os.RemoveAll(dir)
		}
	}
}

// programList is each file under checks as `./<folder>/<program>`, sorted,
// one per line, which names the set.
func programList(checks string) string {
	var programs []string
	_ = filepath.WalkDir(checks, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(checks, path)
			programs = append(programs, "./"+filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(programs)
	return strings.Join(programs, "\n")
}

func installSource(_ actions.Step, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("name the source ref to build")
	}
	if err := conf.CheckSources(); err != nil {
		return err
	}
	if err := installRef(args[0]); err != nil {
		return err
	}
	gopath, err := actions.Call{}.Capture("go", "env", "GOPATH")
	if err != nil {
		return err
	}
	return actions.Path(filepath.Join(gopath, "bin"))
}

// installRef builds every command at ref. A merged pull request's head is
// gone with its branch, so a failed build retries on its merge commit.
func installRef(ref string) error {
	if goInstall(ref) == nil {
		return nil
	}
	merge, number := mergeCommitFor(ref)
	if merge == "" {
		return actions.Fail("go install of " + ref + " failed, and it is not the head of a merged fitness-runner pull request, so no other commit stands in for it.")
	}
	actions.Notice(fmt.Sprintf("Pull request %s merged and its head %s is gone, so fitness builds from its merge commit %s.", number, ref, merge))
	return goInstall(merge)
}

// goInstall builds every command at ref, trying again while GitHub is out
// of reach or too busy to answer.
func goInstall(ref string) error {
	return checkkit.Retry(context.Background(), "go install of "+ref, func() (bool, error) {
		out, err := goDirect().Combined("go", "install", sourceModule()+"@"+ref)
		if out != "" {
			fmt.Fprintln(os.Stderr, out)
		}
		return checkkit.Transient(out), err
	})
}

// mergeCommitFor finds the release repo's pull request the event names. It
// returns its number and, when it merged with head ref, its merge commit.
func mergeCommitFor(ref string) (merge, number string) {
	number = eventNumber()
	if number == "" || !strings.EqualFold(env("GITHUB_REPOSITORY"), conf.ReleaseRepo()) {
		return "", number
	}
	return mergedHead(number, ref), number
}

// mergedHead is the merge commit of pull request number when it merged
// with head ref, or "".
func mergedHead(number, ref string) string {
	var pull struct {
		Merged bool `json:"merged"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
		MergeCommit string `json:"merge_commit_sha"`
	}
	if actions.GhJSON(&pull, "api", pullRequest{number}.path()) != nil || !pull.Merged || pull.Head.SHA != ref {
		return ""
	}
	return pull.MergeCommit
}

// eventNumber is the pull request or issue number the event names, or "".
func eventNumber() string {
	raw, _ := os.ReadFile(env("GITHUB_EVENT_PATH"))
	var event struct {
		PullRequest struct {
			Number json.Number `json:"number"`
		} `json:"pull_request"`
		Issue struct {
			Number json.Number `json:"number"`
		} `json:"issue"`
	}
	_ = json.Unmarshal(raw, &event)
	return string(event.PullRequest.Number) + string(event.Issue.Number)
}

func reportActionOutcome(actions.Step, []string) error {
	status := env("REPORT_STATUS")
	if status == "failure" && env("REPORT_ALREADY_ANNOTATED") != "true" {
		actions.Error("Fitness installation or execution failed; open the action logs for the failed operation and its cause.")
		if err := actions.Env("FITNESS_FAILURE_REPORTED", "true"); err != nil {
			return err
		}
	}
	return actions.Summary(fmt.Sprintf("### Fitness action: %s\n\n[View steps and logs](%s/%s/actions/runs/%s)", status, env("GITHUB_SERVER_URL"), env("GITHUB_REPOSITORY"), env("GITHUB_RUN_ID")))
}

func drawBoxDiagram(actions.Step, []string) error {
	record := performanceRecord("fitness.json")
	if !exists(record) {
		return nil
	}
	return actions.Run(env("FITNESS"), "boxes", record, performanceRecord("fitness.html"))
}

// findingsPages names the env variable listing the checks whose findings
// page draw-findings-pages kept, for report-outcome and the PR comment.
const findingsPages = "FITNESS_FINDINGS_PAGES"

// drawFindingsPages runs `fitness view` for each check that failed in the
// performance record, and names the pages it drew for the later steps.
func drawFindingsPages(actions.Step, []string) error {
	var drawn []string
	for _, name := range failedChecks() {
		if drawFindingsPage(name) {
			drawn = append(drawn, name)
		}
	}
	if len(drawn) == 0 {
		return nil
	}
	if err := nameFindingsPages(drawn); err != nil {
		return err
	}
	return actions.Env(findingsPages, strings.Join(drawn, " "))
}

// failedChecks names each check the performance record says failed with a
// verdict, or none when fitness wrote no record.
func failedChecks() []string {
	data, err := os.ReadFile(performanceRecord("fitness.json"))
	if err != nil {
		return nil
	}
	record, _ := boxes.Parse(data)
	var failed []string
	for _, c := range record.Checks {
		if judgedRed(c) {
			failed = append(failed, c.Name)
		}
	}
	return failed
}

// judgedRed reports whether a check ran to a failing verdict.
func judgedRed(c boxes.Check) bool {
	return !c.Ok && !c.TimedOut && !c.NotStarted
}

// drawFindingsPage draws one check's page into the reports, reporting whether
// fitness printed its path. A failed drawing only warns, since the run's
// verdict is already in.
func drawFindingsPage(name string) bool {
	path, err := actions.Call{}.Capture(env("FITNESS"), "view", name, "--out", findingsFile(name))
	if err != nil {
		actions.Warning("Could not draw the findings page of " + name + ": " + err.Error())
		return false
	}
	return path != ""
}

func reportOutcome(actions.Step, []string) error {
	if env("JOB_STATUS") == "failure" && env("ALREADY_ANNOTATED") != "true" {
		actions.Error("Workflow job " + env("GITHUB_JOB") + " failed; open its logs for the failed step and cause.")
	}
	if page := env(findingsURL); page != "" {
		if err := actions.Summary(fmt.Sprintf("[Open the findings page](%s)\n", page)); err != nil {
			return err
		}
	}
	return summarizeReports(env("REPORTS_URL"))
}

// summarizeReports links the reports artifact at url from the job summary,
// naming each findings page in it.
func summarizeReports(url string) error {
	if url == "" {
		return nil
	}
	line := fmt.Sprintf("[Download complete Fitness reports](%s)", url)
	if pages := strings.Fields(env(findingsPages)); len(pages) > 0 {
		line += ". They hold a findings page for each failed check: `findings/" + strings.Join(pages, ".html`, `findings/") + ".html`."
	}
	return actions.Summary(line)
}
