package distribution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// checkIndexPath is where, under a GitHub server, fitness-checks republishes
// its release index with every check release.
const checkIndexPath = "/may-journal/fitness-checks/releases/download/fitness-check-index/index.json"

// checkIndexURL is the release index under GITHUB_SERVER_URL, which GitHub
// jobs set, else under github.com.
func checkIndexURL() string {
	root := strings.TrimRight(os.Getenv("GITHUB_SERVER_URL"), "/")
	if root == "" {
		root = "https://github.com"
	}
	return root + checkIndexPath
}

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

// checkIndex is the shape of the release index, format 1.
type checkIndex struct {
	Format int `json:"format"`
	Checks map[string]struct {
		Majors   map[string]string       `json:"majors"`
		Versions map[string]checkVersion `json:"versions"`
	} `json:"checks"`
}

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
	// Unanswered, the run asks nothing more, so only exact pins of cached
	// checks still install.
	i.Unanswered = i.Unanswered || errors.Is(err, errUnanswered)
	if errors.Is(err, errNoIndex) || errors.Is(err, errUnanswered) {
		return i.resolveByTags(ctx, pins)
	}
	if err != nil {
		return nil, err
	}
	return index.releases(pins, i.Platform), nil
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

// checkLookupTimeout bounds each read of the check tags, and the wait for a
// connection to the check index, like the runner's GitHub probe. A silent
// network then delays a hook little.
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
	if index, ok := readFresh[checkIndex](i.Cache, checkIndexName, latestFresh); ok {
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

// offlineIndex is the last recorded index, however old, or err without one.
// The run then asks GitHub nothing more, and warn names the fallback.
func (i *Installer) offlineIndex(err error, warn bool) (checkIndex, error) {
	var record freshRecord[checkIndex]
	data, readErr := readCacheFile(filepath.Join(i.Cache, checkIndexName), maxMetadataBytes)
	if readErr != nil || json.Unmarshal(data, &record) != nil || record.Value.Format != 1 {
		return checkIndex{}, err
	}
	i.Unanswered = true
	if warn {
		fmt.Fprintf(i.Log, "fitness: warning: %v, so this run works offline against the index cached %s\n", err, record.Checked.Format(time.DateTime))
	}
	return record.Value, nil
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

// An index read waits checkConnectTimeout for a connection, so a silent
// network delays a hook little. Connected, it waits checkIndexTimeout for
// GitHub's slow release download, trying checkIndexAttempts times in all.
const (
	checkConnectTimeout = checkLookupTimeout
	checkIndexTimeout   = 45 * time.Second
	checkIndexAttempts  = 3
	checkIndexBackoff   = time.Second
)

// errNoConnection marks an index read that never reached GitHub.
var errNoConnection = errors.New("no connection opened")

// errSlowAnswer marks an index read that reached GitHub but got no answer
// within checkIndexTimeout.
var errSlowAnswer = fmt.Errorf("no answer within %s", checkIndexTimeout)

// fetchIndex reads the release index, refusing a format it does not know.
// It asks again after a slow answer or a server error, pausing longer each time.
func (i *Installer) fetchIndex(ctx context.Context) (checkIndex, error) {
	url := checkIndexURL()
	var index checkIndex
	var err error
	for attempt := 1; attempt <= checkIndexAttempts; attempt++ {
		if attempt > 1 && !pause(ctx, checkIndexBackoff<<(attempt-2)) {
			break
		}
		var retry bool
		index, retry, err = i.attemptIndex(ctx, url, attempt)
		if !retry {
			return index, err
		}
	}
	return index, err
}

// pause waits d, or reports false when ctx ends first.
func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// attemptIndex reads the index once. It reports whether a failure is worth
// another attempt, as when GitHub answered slowly or with a server error.
func (i *Installer) attemptIndex(ctx context.Context, url string, attempt int) (checkIndex, bool, error) {
	ctx, watch, done := watchConnection(ctx)
	defer done()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return checkIndex{}, false, err
	}
	fmt.Fprintf(i.Log, "fitness: asking %s for the check release index, attempt %d of %d (gives up after %s without a connection, %s without an answer)\n",
		request.URL.Host, attempt, checkIndexAttempts, checkConnectTimeout, checkIndexTimeout)
	response, err := (&http.Client{Transport: i.Lookup.Transport}).Do(request)
	if err != nil {
		return checkIndex{}, watch.opened(), unansweredIndex(ctx, err)
	}
	defer response.Body.Close()
	return answeredIndex(response, url)
}

// unansweredIndex is errUnanswered for a read that failed with err, naming
// why ctx ended when it did.
func unansweredIndex(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil && !errors.Is(err, cause) {
		return fmt.Errorf("%w: %w: %w", errUnanswered, cause, err)
	}
	return fmt.Errorf("%w: %w", errUnanswered, err)
}

// answeredIndex reads the index from response, reporting whether a failure
// is a server error worth another attempt.
func answeredIndex(response *http.Response, url string) (checkIndex, bool, error) {
	switch {
	case response.StatusCode == http.StatusNotFound:
		return checkIndex{}, false, errNoIndex
	case response.StatusCode != http.StatusOK:
		return checkIndex{}, response.StatusCode >= http.StatusInternalServerError, fmt.Errorf("download %s: HTTP %d", url, response.StatusCode)
	}
	index, err := decodeIndex(response)
	return index, false, err
}

// connectionWatch records whether a read opened a connection.
type connectionWatch struct {
	connected chan struct{}
	once      sync.Once
}

// opened reports whether the read opened a connection.
func (w *connectionWatch) opened() bool {
	select {
	case <-w.connected:
		return true
	default:
		return false
	}
}

// watchConnection is ctx bounded by checkIndexTimeout, and ended with
// errNoConnection unless a connection opens within checkConnectTimeout.
// done releases it once the answer is read.
func watchConnection(ctx context.Context) (context.Context, *connectionWatch, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	ctx, stop := context.WithTimeoutCause(ctx, checkIndexTimeout, errSlowAnswer)
	watch := &connectionWatch{connected: make(chan struct{})}
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) {
		watch.once.Do(func() { close(watch.connected) })
	}})
	go func() {
		timer := time.NewTimer(checkConnectTimeout)
		defer timer.Stop()
		select {
		case <-timer.C:
			cancel(errNoConnection)
		case <-watch.connected:
		case <-ctx.Done():
		}
	}()
	return ctx, watch, func() { stop(); cancel(nil) }
}

// decodeIndex reads a format 1 index from response.
func decodeIndex(response *http.Response) (checkIndex, error) {
	var index checkIndex
	data, err := readBounded(response.Body, maxMetadataBytes)
	if err == nil {
		err = json.Unmarshal(data, &index)
	}
	if err == nil && index.Format != 1 {
		err = fmt.Errorf("the check release index has format %d; this fitness-install reads format 1, so update it", index.Format)
	}
	return index, err
}
