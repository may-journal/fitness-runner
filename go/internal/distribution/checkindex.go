package distribution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// checkIndexURL is the release index fitness-checks republishes with every
// check release.
const checkIndexURL = checksRoot + "/download/fitness-check-index/index.json"

// checkIndexName is the cache file recording the last index read.
const checkIndexName = "check-index.json"

// errNoIndex says fitness-checks publishes no release index yet, so pins
// resolve through the check tags instead.
var errNoIndex = errors.New("fitness-checks publishes no release index")

// errUnanswered marks an index read that got no answer from the network.
var errUnanswered = errors.New("GitHub did not answer the check release index")

// checkRelease is one check release to install. URL and SHA256 are empty
// when tags resolved it, and the release's own files give them.
type checkRelease struct {
	Tag, URL, SHA256 string
}

// checkIndex is the shape of the release index, format 1. Bundle is nil
// while fitness-checks publishes no bundle.
type checkIndex struct {
	Format int `json:"format"`
	Checks map[string]struct {
		Majors   map[string]string       `json:"majors"`
		Versions map[string]checkVersion `json:"versions"`
	} `json:"checks"`
	Bundle *bundleIndex `json:"bundle,omitempty"`
}

// indexFresh is how long a recorded index read stands without asking
// again, so a new check release reaches runs within it.
const indexFresh = 5 * time.Minute

// checkVersion is one check version in the index: its tag, its artifact
// per platform, and the fields its --describe declares. A version listed
// before checks declared fields has none, so every file reaches it.
type checkVersion struct {
	Tag       string `json:"tag"`
	Artifacts map[string]struct {
		URL    string `json:"url"`
		SHA256 string `json:"sha256"`
	} `json:"artifacts"`
	Files    string                 `json:"files"`
	Exclude  string                 `json:"exclude"`
	Needs    string                 `json:"needs"`
	Requires []checkkit.Requirement `json:"requires"`
}

// freshRecord is one answer from GitHub and when it came.
type freshRecord[T any] struct {
	Value   T         `json:"value"`
	Checked time.Time `json:"checked"`
}

// readFresh returns the answer recorded in the cache file name, and whether
// one younger than within was there.
func readFresh[T any](cache, name string, within time.Duration) (T, bool) {
	var record freshRecord[T]
	data, err := readCacheFile(filepath.Join(cache, name), maxMetadataBytes)
	ok := err == nil && json.Unmarshal(data, &record) == nil && time.Since(record.Checked) < within
	return record.Value, ok
}

// recordFresh records an answer in the cache file name. A record that cannot
// be written only means the next run asks again.
func recordFresh[T any](cache, name string, value T) {
	data, err := json.Marshal(freshRecord[T]{Value: value, Checked: time.Now()})
	if err == nil && os.MkdirAll(cache, 0700) == nil {
		_ = writeAtomic(filepath.Join(cache, name), data)
	}
}

// ReleasedChecks names every check the fitness-checks release index lists,
// in name order. Only the index lists them all, so a read that fails says
// to pin each check instead.
func (i *Installer) ReleasedChecks(ctx context.Context) ([]string, error) {
	index, err := i.readIndex(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the fitness-checks release index: %w; pin each check in checkVersions instead", err)
	}
	return slices.Sorted(maps.Keys(index.Checks)), nil
}

// resolvePins turns each pin into its release, in order: through the release
// index, else through the check tags while fitness-checks publishes none.
func (i *Installer) resolvePins(ctx context.Context, pins []CheckPin) ([]checkRelease, error) {
	index, err := i.readIndex(ctx)
	// Unanswered, the run looks up nothing more, so only exact pins of
	// cached checks install, unless the run fills the cache.
	i.Unanswered = i.Unanswered || errors.Is(err, errUnanswered)
	if errors.Is(err, errNoIndex) || errors.Is(err, errUnanswered) {
		return i.resolveByTags(ctx, pins)
	}
	if err != nil {
		return nil, err
	}
	return i.releases(index, pins), nil
}

// releases resolves each pin through index, preferring cached releases
// offline.
func (i *Installer) releases(index checkIndex, pins []CheckPin) []checkRelease {
	releases := index.releases(pins, i.Platform)
	if i.Unanswered {
		i.preferCached(pins, releases)
	}
	return releases
}

// preferCached gives each major pin whose release is uncached the newest
// cached release under it. A CI cache restored from a newer index holds it.
func (i *Installer) preferCached(pins []CheckPin, releases []checkRelease) {
	cached := i.cachedTags()
	for k, pin := range pins {
		if tag := newestUnder(cached, pin.Name, pin.Pin); tag != "" && i.uncachedMajor(pin, releases[k]) {
			releases[k] = checkRelease{Tag: tag}
		}
	}
}

// uncachedMajor reports whether pin names a major and the cache lacks the
// program of release.
func (i *Installer) uncachedMajor(pin CheckPin, release checkRelease) bool {
	return !exactPin.MatchString(pin.Pin) && (release.Tag == "" || !exists(i.checkPath(pin.Name, release)))
}

// cachedTags names each check release whose program the cache holds for
// this platform.
func (i *Installer) cachedTags() []string {
	suffix := "-" + i.Platform + ".tar"
	folders, _ := filepath.Glob(filepath.Join(i.Cache, checksFolder, "*"+suffix))
	tags := make([]string, len(folders))
	for k, folder := range folders {
		tags[k] = strings.TrimSuffix(filepath.Base(folder), suffix)
	}
	return tags
}

// releases resolves each pin through the index, in order.
func (index checkIndex) releases(pins []CheckPin, platform string) []checkRelease {
	releases := make([]checkRelease, len(pins))
	for k, pin := range pins {
		releases[k] = index.release(pin, platform)
	}
	return releases
}

// release finds pin's artifact for platform: an exact version, or the
// version the index names for a major. An exact pin the index lacks takes
// its tag's own files; a major it lacks resolves to nothing.
func (index checkIndex) release(pin CheckPin, platform string) checkRelease {
	version := index.version(pin)
	artifact, ok := version.Artifacts[platform]
	switch {
	case ok && version.Tag != "":
		return checkRelease{Tag: version.Tag, URL: artifact.URL, SHA256: artifact.SHA256}
	case exactPin.MatchString(pin.Pin):
		return checkRelease{Tag: checkPrefix + pin.Name + "-" + pin.Pin}
	}
	return checkRelease{}
}

// version is the index entry pin names: an exact version, or the version
// the index names for a major. A pin the index lacks gets the zero entry.
func (index checkIndex) version(pin CheckPin) checkVersion {
	check := index.Checks[pin.Name]
	version := strings.TrimPrefix(pin.Pin, "v")
	if !exactPin.MatchString(pin.Pin) {
		version = check.Majors[version]
	}
	return check.Versions[version]
}

// checkLookupTimeout bounds each read of the check index or tags, like the
// runner's GitHub probe. A silent network then delays a hook little.
const checkLookupTimeout = 2 * time.Second

// checkLookup is the lookup client with checkLookupTimeout.
func (i *Installer) checkLookup() *http.Client {
	return &http.Client{Timeout: checkLookupTimeout, Transport: i.Lookup.Transport}
}

// indexMu lets one index read run at a time. Fetches side by side that find
// the record stale then wait for one read and find it fresh.
var indexMu sync.Mutex

// readIndex returns a fresh recorded index, else reads and records it, or,
// when GitHub did not answer, the last one recorded. errNoIndex means
// fitness-checks has none; any other answer that fails stays an error.
func (i *Installer) readIndex(ctx context.Context) (checkIndex, error) {
	indexMu.Lock()
	defer indexMu.Unlock()
	if index, ok := readFresh[checkIndex](i.Cache, checkIndexName, indexFresh); ok {
		return index, publishedIndex(index)
	}
	if _, ok := readFresh[bool](i.Cache, unansweredName, unansweredFresh); ok {
		return i.offlineIndex(errUnanswered, false)
	}
	index, err := i.fetchIndex(ctx)
	i.recordIndex(index, err)
	if errors.Is(err, errUnanswered) {
		return i.offlineIndex(err, true)
	}
	return index, err
}

// offlineIndex is the last recorded index, however old, else the index this
// release embeds, or err without either. The run then asks GitHub nothing
// more, and warn names the fallback.
func (i *Installer) offlineIndex(err error, warn bool) (checkIndex, error) {
	var record freshRecord[checkIndex]
	data, readErr := readCacheFile(filepath.Join(i.Cache, checkIndexName), maxMetadataBytes)
	if readErr != nil || json.Unmarshal(data, &record) != nil || record.Value.Format != 1 {
		return i.embeddedFallback(err, warn)
	}
	i.Unanswered = true
	if warn {
		fmt.Fprintf(i.Log, "fitness: warning: %v, so this run works offline against the index cached %s\n", err, record.Checked.Format(time.DateTime))
	}
	return record.Value, nil
}

// embeddedFallback is the index this release embeds, for a fresh cache such
// as a CI runner's, or err in a source build.
func (i *Installer) embeddedFallback(err error, warn bool) (checkIndex, error) {
	index, ok := embeddedIndex()
	if !ok {
		return checkIndex{}, err
	}
	i.Unanswered = true
	if warn {
		fmt.Fprintf(i.Log, "fitness: warning: %v, so this run works offline against the index embedded in this release\n", err)
	}
	return index, nil
}

// recordIndex records an index read. A missing index is format 0, so runs
// ask again later; an unanswered read has its own record.
func (i *Installer) recordIndex(index checkIndex, err error) {
	switch {
	case err == nil || errors.Is(err, errNoIndex):
		recordFresh(i.Cache, checkIndexName, index)
	case errors.Is(err, errUnanswered):
		recordFresh(i.Cache, unansweredName, true)
	}
}

// unansweredName records an index read that got no answer, so the next hook
// of the same commit does not wait for it again.
const unansweredName = "check-index-unanswered.json"

// unansweredFresh is how long an unanswered index read stands.
const unansweredFresh = time.Minute

// publishedIndex is errNoIndex for a recorded missing index, else nil.
func publishedIndex(index checkIndex) error {
	if index.Format == 0 {
		return errNoIndex
	}
	return nil
}

// fetchIndex reads the release index, trying again as retried allows and
// refusing a format it does not know. A missing index is errNoIndex.
func (i *Installer) fetchIndex(ctx context.Context) (checkIndex, error) {
	var index checkIndex
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, checkIndexURL, nil)
	if err != nil {
		return index, err
	}
	client := i.checkLookup()
	i.announce(client, "the check release index", request)
	err = retried(ctx, "the check release index read", func() (err error) {
		index, err = indexAnswer(client, request)
		return err
	})
	return index, err
}

// indexAnswer is the index one read of request through client gets.
func indexAnswer(client *http.Client, request *http.Request) (checkIndex, error) {
	response, err := client.Do(request)
	if err != nil {
		return checkIndex{}, fmt.Errorf("%w: %w", errUnanswered, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return checkIndex{}, errNoIndex
	}
	if response.StatusCode != http.StatusOK {
		return checkIndex{}, fmt.Errorf("download %s: HTTP %d", checkIndexURL, response.StatusCode)
	}
	return decodeIndex(response)
}

// decodeIndex reads a format 1 index from response.
func decodeIndex(response *http.Response) (checkIndex, error) {
	data, err := readBounded(response.Body, maxMetadataBytes)
	if err != nil {
		return checkIndex{}, fmt.Errorf("read the check release index: %w", err)
	}
	return decodeIndexBytes(data)
}

// decodeIndexBytes reads a format 1 index from data.
func decodeIndexBytes(data []byte) (checkIndex, error) {
	var index checkIndex
	err := json.Unmarshal(data, &index)
	if err == nil && index.Format != 1 {
		err = fmt.Errorf("the check release index has format %d; this fitness-install reads format 1, so update it", index.Format)
	}
	return index, err
}
