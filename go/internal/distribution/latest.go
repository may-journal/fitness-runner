package distribution

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// latestName is the cache file recording the release repo's last latest
// release lookup. Hooks run in quick succession then ask GitHub once.
func latestName() string {
	return conf.SourceFile("latest-release.json", conf.ReleaseRepo(), conf.DefaultReleaseRepo)
}

// latestFresh is how long a recorded answer stands without asking again.
const latestFresh = 10 * time.Minute

// latestPath is the releases API path of the release repo, appended to
// the API root.
func latestPath() string {
	return "/repos/" + conf.ReleaseRepo() + "/releases/latest"
}

// latestRecord is one answer to the latest release lookup and when it came.
type latestRecord struct {
	Tag     string    `json:"tag"`
	Checked time.Time `json:"checked"`
}

// latestURL is the releases API endpoint under GITHUB_API_URL, which GitHub
// jobs set, or under the public API.
func latestURL() string {
	if root := strings.TrimRight(os.Getenv("GITHUB_API_URL"), "/"); root != "" {
		return root + latestPath()
	}
	return "https://api.github.com" + latestPath()
}

// resolveLatest answers from a fresh recorded lookup, else asks GitHub and
// records the answer. When GitHub refuses, it falls back to the recorded or
// newest installed version with one warning.
func (i *Installer) resolveLatest(ctx context.Context) (string, error) {
	record := i.readLatest(latestName())
	if record.Tag != "" && time.Since(record.Checked) < latestFresh {
		fmt.Fprintf(i.Log, "fitness: latest resolved to %s (checked %s ago)\n", record.Tag, time.Since(record.Checked).Round(time.Second))
		return normalizeVersion(record.Tag)
	}
	tag, err := i.lookupLatest(ctx)
	if err != nil {
		return i.fallBack(err, record.Tag)
	}
	fmt.Fprintf(i.Log, "fitness: latest resolved to %s\n", tag)
	i.writeLatest(latestName(), tag)
	return normalizeVersion(tag)
}

// fallBack answers a failed lookup with the recorded tag, else the newest
// installed version, and one warning naming the failure. With neither, the
// failure stands.
func (i *Installer) fallBack(failure error, recorded string) (string, error) {
	i.Unanswered = true
	if recorded == "" {
		recorded = i.newestInstalled("")
	}
	if recorded == "" {
		return "", failure
	}
	version, err := normalizeVersion(recorded)
	fmt.Fprintf(i.Log, "fitness: warning: %v; using %s\n", failure, version)
	return version, err
}

// lookupLatest asks the releases API for the newest release tag.
func (i *Installer) lookupLatest(ctx context.Context) (string, error) {
	data, err := i.askReleases(ctx, i.LatestURL, "the latest release")
	if err != nil {
		return "", err
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return "", err
	}
	_, err = normalizeVersion(release.Tag)
	return release.Tag, err
}

// newestListed is the highest release of major from a fresh recorded lookup,
// else from the releases API, recording its answer.
func (i *Installer) newestListed(ctx context.Context, major string) (string, error) {
	name := conf.SourceFile("latest-v"+major+"-release.json", conf.ReleaseRepo(), conf.DefaultReleaseRepo)
	if record := i.readLatest(name); record.Tag != "" && time.Since(record.Checked) < latestFresh {
		return record.Tag, nil
	}
	tag, err := i.lookupMajor(ctx, major)
	if err == nil {
		i.writeLatest(name, tag)
	}
	return tag, err
}

// lookupMajor asks the releases API for its newest releases and gives the
// highest one of major.
func (i *Installer) lookupMajor(ctx context.Context, major string) (string, error) {
	data, err := i.askReleases(ctx, strings.TrimSuffix(i.LatestURL, "/latest"), "the releases of major v"+major)
	if err != nil {
		return "", err
	}
	var releases []struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(data, &releases); err != nil {
		return "", err
	}
	tags := make([]string, len(releases))
	for n, release := range releases {
		tags[n] = release.Tag
	}
	if newest := highestOf(tags, major); newest != "" {
		return newest, nil
	}
	return "", fmt.Errorf("GitHub lists no recent release of major v%s", major)
}

// highestOf is the highest version of major among tags, or "" for none.
func highestOf(tags []string, major string) string {
	newest := ""
	for _, tag := range tags {
		if version, err := normalizeVersion(tag); err == nil && ofMajor(version, major) && newer(version, newest) {
			newest = version
		}
	}
	return newest
}

// askReleases gets url from the releases API through the lookup client,
// signed in when a GitHub token is at hand.
func (i *Installer) askReleases(ctx context.Context, url, what string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	i.announce(i.Lookup, what, request)
	request.Header.Set("Accept", "application/vnd.github+json")
	if token := githubToken(ctx); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return read(i.Lookup, request, maxMetadataBytes)
}

// githubToken is GH_TOKEN, else GITHUB_TOKEN, else what a logged-in gh
// prints, or "" when none is at hand.
func githubToken(ctx context.Context) string {
	if token := envToken(); token != "" {
		return token
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// envToken is GH_TOKEN, else GITHUB_TOKEN, or "" when neither is set. The
// check tag lookup reads only these, so a push starts no gh.
func envToken() string {
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if token := strings.TrimSpace(os.Getenv(name)); token != "" {
			return token
		}
	}
	return ""
}

// readLatest returns the lookup recorded in name, or an empty record when none is
// recorded or the record names no valid version.
func (i *Installer) readLatest(name string) latestRecord {
	var record latestRecord
	data, err := readCacheFile(filepath.Join(i.Cache, name), maxMetadataBytes)
	if err != nil || json.Unmarshal(data, &record) != nil {
		return latestRecord{}
	}
	if _, err := normalizeVersion(record.Tag); err != nil {
		return latestRecord{}
	}
	return record
}

// writeLatest records a lookup's answer in name. A record that cannot be written
// only means the next run asks GitHub again.
func (i *Installer) writeLatest(name, tag string) {
	data, err := json.Marshal(latestRecord{Tag: tag, Checked: time.Now()})
	if err != nil || os.MkdirAll(i.Cache, 0700) != nil {
		return
	}
	_ = writeAtomic(filepath.Join(i.Cache, name), data)
}

// newestInstalled is the highest version with an intact installed bundle
// for this platform, of major unless major is "", or "" when none is
// installed.
func (i *Installer) newestInstalled(major string) string {
	entries, err := os.ReadDir(i.Cache)
	if err != nil {
		return ""
	}
	pattern := regexp.MustCompile(`^fitness-([0-9]+\.[0-9]+\.[0-9]+)-` + regexp.QuoteMeta(i.Platform) + `-[a-f0-9]{64}$`)
	newest := ""
	for _, entry := range entries {
		if version := i.installed(pattern, entry.Name()); ofMajor(version, major) && newer(version, newest) {
			newest = version
		}
	}
	return newest
}

// ofMajor reports whether version is of major, which "" matches always.
func ofMajor(version, major string) bool {
	return major == "" || strings.HasPrefix(version, major+".")
}

// installed is the version a cache entry holds intact, or "" when it is no
// bundle for this platform or is damaged.
func (i *Installer) installed(pattern *regexp.Regexp, name string) string {
	match := pattern.FindStringSubmatch(name)
	if match == nil || recordedBundle(filepath.Join(i.Cache, name)) == "" {
		return ""
	}
	return match[1]
}

// newer reports whether version a is above b. Any version is above "", and
// "" is above none.
func newer(a, b string) bool {
	if a == "" || b == "" {
		return a != ""
	}
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for part := range left {
		x, _ := strconv.Atoi(left[part])
		y, _ := strconv.Atoi(right[part])
		if x != y {
			return x > y
		}
	}
	return false
}
