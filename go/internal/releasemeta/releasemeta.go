// cspell:ignore autorelease releasemeta
package releasemeta

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/changelog"
)

var versionHeading = regexp.MustCompile(`(?m)^#{2,} \[?\d+\.\d+\.\d+.*$`)

// compareLink is the version heading's link: a compare view, or the commits a
// first release links.
var compareLink = regexp.MustCompile(`\]\((https://[^)\s]+/(?:compare|commits)/[^)\s]+)\)`)
var issueMarker = regexp.MustCompile(`<!-- fitness-release-issue:(\d+) -->`)

type Client struct{ Root, Repo string }

type pullRequest struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Body   string `json:"body"`
	Base   struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Head struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

type issue struct {
	Number      int    `json:"number"`
	Body        string `json:"body"`
	PullRequest any    `json:"pull_request"`
}

// releaseHeading is the version heading line between Release Please's note
// delimiters, such as "## [1.6.0](compare link) (2026-10-11)".
func releaseHeading(body string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	first, last := lineIndex(lines, "---"), lineLastIndex(lines, "---")
	if first < 0 || last <= first {
		return "", fmt.Errorf("missing Release Please note delimiters")
	}
	heading := versionHeading.FindString(strings.Join(lines[first+1:last], "\n"))
	if heading == "" {
		return "", fmt.Errorf("missing Release Please version heading")
	}
	return strings.TrimSpace(heading), nil
}

// FormatBody rewrites a release PR body to the PR template, keeping only the
// version heading Release Please reads. It links at sha, from tag since or,
// when that is empty, from the first commit.
func FormatBody(body string, issueNumber int, repo, sha, since string, added []string) (string, error) {
	heading, err := releaseHeading(body)
	if err != nil {
		return "", err
	}
	base := "https://github.com/" + repo
	ships := fmt.Sprintf("- What ships: the [entry files](%s/tree/%s/%s) at this commit.", base, sha, changelog.EntryDir)
	if m := compareLink.FindStringSubmatch(heading); m != nil {
		commits := fmt.Sprintf("%s/commits/%s", base, sha)
		if since != "" {
			commits = fmt.Sprintf("%s/compare/%s...%s", base, since, sha)
			ships = shipsSince(base, sha, since, commits, added)
		}
		heading = strings.Replace(heading, m[1], commits, 1)
	}
	heading = "### " + strings.TrimLeft(heading, "# ")
	return fmt.Sprintf("> Prepare a reviewed Fitness release.\n\n## Background\n\nRelease Please groups merged changes for the next release. Binary builds and public checks run after this PR merges, and the tagged release lists the notes of its entry files.\n\nCloses #%d. Agent: Release Please.\n\n<!-- fitness-release-issue:%d -->\n\n## Changelog\n\n---\n\n%s\n\n%s\n\n---\nRelease Please manages this release PR.\n", issueNumber, issueNumber, heading, ships), nil
}

// maxListItems is the most items one list may hold, as the prose-budget
// check allows by default, which pr-check applies to this body. That check
// lives in fitness-checks, so requirement 0008.4 runs it on this body.
const maxListItems = 8

// shipsSince is the `## Changelog` list of a release since tag since: the
// compare view, then one link per added entry file at sha. Links that would
// make the list too long go in numbered groups of at most maxListItems.
func shipsSince(base, sha, since, compare string, added []string) string {
	if len(added) == 0 {
		return fmt.Sprintf("- What ships: no entry files since %s; see the [compare view](%s).", since, compare)
	}
	ships := fmt.Sprintf("- What ships: the entry files added since %s, and the [compare view](%s).", since, compare)
	links := make([]string, len(added))
	for n, p := range added {
		links[n] = fmt.Sprintf("- [`%s`](%s/blob/%s/%s)", p, base, sha, p)
	}
	if len(links) < maxListItems {
		return strings.Join(append([]string{ships}, links...), "\n")
	}
	groups := []string{ships}
	for start := 0; start < len(links); start += maxListItems {
		end := min(start+maxListItems, len(links))
		groups = append(groups, fmt.Sprintf("#### Entries %d to %d\n\n%s", start+1, end, strings.Join(links[start:end], "\n")))
	}
	return strings.Join(groups, "\n\n")
}

// publishedBefore is the newest published release tag reachable from commit
// head, or "" when none is.
func (c Client) publishedBefore(ctx context.Context, head string) (string, error) {
	if err := changelog.FetchCommit(c.Root, head); err != nil {
		return "", err
	}
	tags, err := changelog.ReleaseTags(c.Root, head)
	if err != nil {
		return "", err
	}
	releases, err := c.releases(ctx)
	return newestPublished(tags, releases), err
}

// addedEntries are the entry files head added since tag since, newest name
// first, or none for a first release.
func (c Client) addedEntries(since, head string) ([]string, error) {
	if since == "" {
		return nil, nil
	}
	paths, err := changelog.AddedPaths(c.Root, since, head)
	slices.Reverse(paths)
	return paths, err
}

func (c Client) UpdateReleasePR(ctx context.Context, number int) error {
	pr, err := c.loadValidPR(ctx, number)
	if err != nil {
		return err
	}
	tracking, err := c.trackingIssue(ctx, pr)
	if err != nil {
		return err
	}
	body, err := c.releaseBody(ctx, pr, tracking)
	if err != nil {
		return err
	}
	if body == pr.Body {
		return nil
	}
	return c.updatePRBody(ctx, number, body)
}

// releaseBody is pr's body in the PR template, closing issue tracking and
// linking the entry files added since the last published release.
func (c Client) releaseBody(ctx context.Context, pr pullRequest, tracking int) (string, error) {
	since, err := c.publishedBefore(ctx, pr.Head.SHA)
	if err != nil {
		return "", err
	}
	added, err := c.addedEntries(since, pr.Head.SHA)
	if err != nil {
		return "", err
	}
	return FormatBody(pr.Body, tracking, c.Repo, pr.Head.SHA, since, added)
}

func (c Client) loadValidPR(ctx context.Context, number int) (pullRequest, error) {
	var pr pullRequest
	if err := c.apiJSON(ctx, &pr, "repos/"+c.Repo+"/pulls/"+strconv.Itoa(number)); err != nil {
		return pr, err
	}
	return pr, validatePR(pr, c.Repo)
}

func (c Client) updatePRBody(ctx context.Context, number int, body string) error {
	data, _ := json.Marshal(map[string]string{"body": body})
	_, err := c.api(ctx, "--method", "PATCH", "repos/"+c.Repo+"/pulls/"+strconv.Itoa(number), "--input", "-", string(data))
	return err
}

func (c Client) EnsureTrackingIssue(ctx context.Context, key, title, body string) (int, error) {
	marker := "<!-- fitness-release-tracking:" + key + " -->"
	var issues []issue
	if err := c.apiJSON(ctx, &issues, "repos/"+c.Repo+"/issues?state=all&per_page=100"); err != nil {
		return 0, err
	}
	if number := matchingIssue(issues, marker); number != 0 {
		return number, nil
	}
	return c.createIssue(ctx, title, body+"\n\n"+marker)
}

func matchingIssue(issues []issue, marker string) int {
	for _, candidate := range issues {
		if candidate.PullRequest == nil && strings.Contains(candidate.Body, marker) {
			return candidate.Number
		}
	}
	return 0
}

func (c Client) createIssue(ctx context.Context, title, body string) (int, error) {
	data, _ := json.Marshal(map[string]string{"title": title, "body": body})
	var created issue
	if err := c.apiJSONInput(ctx, &created, "repos/"+c.Repo+"/issues", data); err != nil {
		return 0, err
	}
	return created.Number, nil
}

func (c Client) trackingIssue(ctx context.Context, pr pullRequest) (int, error) {
	if match := issueMarker.FindStringSubmatch(pr.Body); match != nil {
		return strconv.Atoi(match[1])
	}
	return c.EnsureTrackingIssue(ctx, "pr-"+strconv.Itoa(pr.Number), "Publish Fitness release from PR #"+strconv.Itoa(pr.Number), "Track the reviewed release in #"+strconv.Itoa(pr.Number)+". Release Please owns the version and notes; GoReleaser builds the binaries.")
}

func validatePR(pr pullRequest, repo string) error {
	if pr.State != "open" || pr.Base.Ref != "main" {
		return fmt.Errorf("release PR must target main and be open")
	}
	if !validReleaseHead(pr, repo) {
		return fmt.Errorf("unexpected release PR source")
	}
	if !hasPendingLabel(pr) {
		return fmt.Errorf("missing release lifecycle label")
	}
	_, err := releaseHeading(pr.Body)
	return err
}

func validReleaseHead(pr pullRequest, repo string) bool {
	return pr.Head.Repo.FullName == repo && strings.HasPrefix(pr.Head.Ref, "release-please--branches--main")
}
func hasPendingLabel(pr pullRequest) bool {
	for _, label := range pr.Labels {
		if label.Name == "autorelease: pending" {
			return true
		}
	}
	return false
}

func (c Client) apiJSON(ctx context.Context, target any, endpoint string) error {
	out, err := c.api(ctx, endpoint)
	if err != nil {
		return err
	}
	return json.Unmarshal(out, target)
}

func (c Client) apiJSONInput(ctx context.Context, target any, endpoint string, data []byte) error {
	out, err := c.api(ctx, "--method", "POST", endpoint, "--input", "-", string(data))
	if err != nil {
		return err
	}
	return json.Unmarshal(out, target)
}

func (c Client) api(ctx context.Context, args ...string) ([]byte, error) {
	input := ""
	if len(args) > 1 && args[len(args)-2] == "-" {
		input, args = args[len(args)-1], args[:len(args)-1]
	}
	cmd := exec.CommandContext(ctx, "gh", append([]string{"api"}, args...)...)
	cmd.Dir = c.Root
	cmd.Stdin = strings.NewReader(input)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func lineIndex(lines []string, target string) int {
	for i, line := range lines {
		if line == target {
			return i
		}
	}
	return -1
}
func lineLastIndex(lines []string, target string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i] == target {
			return i
		}
	}
	return -1
}
