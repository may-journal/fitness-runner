package distribution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/bundle"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// exactPin matches a pin naming one release, such as v1.2.3.
var exactPin = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// errNoBundle says the release index lists no bundle the pins share, so no
// check installs. Checks download only as a bundle.
var errNoBundle = errors.New("the fitness-checks release index lists no bundle")

// bundleIndex is the "bundle" key of the release index: the newest bundle
// of each major, and what each holds.
type bundleIndex struct {
	Latest   string                        `json:"latest"`
	Majors   map[string]string             `json:"majors"`
	Versions map[string]bundleIndexVersion `json:"versions"`
}

// bundleIndexVersion is one bundle release in the index: its tag, the
// version of each check it holds, and its archive per platform.
type bundleIndexVersion struct {
	Tag       string            `json:"tag"`
	Checks    map[string]string `json:"checks"`
	Artifacts map[string]struct {
		URL    string `json:"url"`
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
	} `json:"artifacts"`
}

// bundlePin is the one pin every check shares, which pins the bundle. It
// is false when pins differ, as an older engine's per-check pins may.
func bundlePin(pins []CheckPin) (string, bool) {
	if len(pins) == 0 {
		return "", false
	}
	for _, pin := range pins[1:] {
		if pin.Pin != pins[0].Pin {
			return "", false
		}
	}
	return pins[0].Pin, true
}

// version is the exact bundle version pin names: itself when exact, else
// its major's newest the index lists, or "" for none.
func (b *bundleIndex) version(pin string) string {
	if exactPin.MatchString(pin) {
		return pin
	}
	if number := b.Majors[strings.TrimPrefix(pin, "v")]; number != "" {
		return "v" + number
	}
	return ""
}

// newerMajor is the line that names the newest major when pin is an older one,
// or "" for none. An exact pin asked for its release, so it has none.
func (b *bundleIndex) newerMajor(pin string) string {
	latest, _, _ := strings.Cut(b.Latest, ".")
	pinned, pinErr := strconv.Atoi(strings.TrimPrefix(pin, "v"))
	newest, err := strconv.Atoi(latest)
	if pinErr != nil || err != nil || newest <= pinned {
		return ""
	}
	return fmt.Sprintf(`fitness: this repo runs the %s checks, and v%d is out, so it gets no new checks; set "checkVersions": {"*": "v%d"} in .fitnessrc.json`, pin, newest, newest)
}

// installChecksBundle installs the bundle the pins share and returns a
// folder linking each pinned check it holds to its program. errNoBundle
// means the index lists none, or the pins differ.
func (i *Installer) installChecksBundle(ctx context.Context, pins []CheckPin) (string, error) {
	index, pin, err := i.pinnedBundle(ctx, pins)
	if err != nil {
		return "", err
	}
	if notice := index.newerMajor(pin); notice != "" {
		fmt.Fprintln(i.Log, notice)
	}
	start := time.Now()
	got, err := i.installIndexed(ctx, index, pin)
	if err != nil {
		return "", err
	}
	names := bundledNames(pins, got)
	dir, err := bundleSet(i.Cache, got.Program, names)
	if err == nil {
		fmt.Fprintln(i.Log, "fitness: "+bundleDownloaded(got, start)+fmt.Sprintf("installed %d checks in %s", len(names), dir))
	}
	return dir, err
}

// pinnedBundle is the bundle index and the pin the pins share, or
// errNoBundle when they differ or the release index lists no bundle.
func (i *Installer) pinnedBundle(ctx context.Context, pins []CheckPin) (*bundleIndex, string, error) {
	pin, shared := bundlePin(pins)
	if !shared {
		return nil, "", errNoBundle
	}
	index, err := i.bundleIndex(ctx)
	return index, pin, err
}

// bundleIndex is the bundle key of the release index, or errNoBundle when
// it lists none or cannot be read.
func (i *Installer) bundleIndex(ctx context.Context) (*bundleIndex, error) {
	index, err := i.readIndex(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errNoBundle, err)
	}
	if index.Bundle == nil {
		return nil, errNoBundle
	}
	return index.Bundle, nil
}

// bundleDownloaded says which bundle the install downloaded and how long
// it took, or nothing when the cache held it.
func bundleDownloaded(got InstalledBundle, start time.Time) string {
	if !got.Downloaded {
		return ""
	}
	return fmt.Sprintf("downloaded bundle %s with %d checks in %s and ", got.Index.Version, len(got.Index.Checks), time.Since(start).Round(100*time.Millisecond))
}

// installIndexed returns the cached bundle pin names, or downloads it from
// the archive the index lists, verified by its SHA-256.
func (i *Installer) installIndexed(ctx context.Context, index *bundleIndex, pin string) (InstalledBundle, error) {
	version, err := i.bundleVersion(index, pin)
	if err != nil {
		return InstalledBundle{}, err
	}
	dir := i.bundleDir(version)
	if b, err := readBundle(dir, version); err == nil {
		return b, nil
	}
	if i.offline() {
		return InstalledBundle{}, fmt.Errorf("GitHub did not answer, so bundle %s of the checks does not download", version)
	}
	if err := i.downloadChecksBundle(ctx, index, version, dir); err != nil {
		return InstalledBundle{}, err
	}
	b, err := readBundle(dir, version)
	b.Downloaded = true
	return b, err
}

// bundleVersion is the exact version of the bundle pin names. Offline, a
// major takes the newest cached bundle under it.
func (i *Installer) bundleVersion(index *bundleIndex, pin string) (string, error) {
	version := index.version(pin)
	if i.Unanswered {
		version = cmp.Or(i.newestCachedBundle(pin), version)
	}
	if version == "" {
		return "", fmt.Errorf("%w for %s; it lists majors %s", errNoBundle, pin, strings.Join(slices.Sorted(maps.Keys(index.Majors)), ", "))
	}
	return version, nil
}

// downloadChecksBundle downloads this platform's archive of the bundle at
// version and unpacks it into dir.
func (i *Installer) downloadChecksBundle(ctx context.Context, index *bundleIndex, version, dir string) error {
	asset := bundle.Asset(version, i.Platform)
	data, err := i.bundleArchive(ctx, index, version, asset)
	if err != nil {
		return err
	}
	if err := unpackBundle(data, dir); err != nil {
		return fmt.Errorf("%s: %w", asset, err)
	}
	return nil
}

// bundleArchive downloads asset, verified by its SHA-256. The index gives
// its URL and hash, and a version it no longer lists takes its release's.
func (i *Installer) bundleArchive(ctx context.Context, index *bundleIndex, version, asset string) ([]byte, error) {
	artifact, listed := index.Versions[strings.TrimPrefix(version, "v")].Artifacts[i.Platform]
	if !listed {
		return i.verifiedBundle(ctx, conf.ChecksRepo(), bundle.TagPrefix+version, asset)
	}
	return i.verified(artifact.SHA256, asset, func() ([]byte, error) {
		return i.download(ctx, artifact.URL, asset)
	})
}

// bundleDir is where the cache keeps the checks bundle at version. It sits
// beside the single check releases, so one CI cache path holds both.
func (i *Installer) bundleDir(version string) string {
	return filepath.Join(i.Cache, checksFolder, bundle.Asset(version, i.Platform))
}

// newestCachedBundle is the newest intact cached bundle under pin's major,
// or "" for none. A CI cache restored from a newer index holds it.
func (i *Installer) newestCachedBundle(pin string) string {
	if exactPin.MatchString(pin) {
		return ""
	}
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(bundle.TagPrefix) + `(` + regexp.QuoteMeta(pin) + `\.[0-9]+\.[0-9]+)-` + regexp.QuoteMeta(i.Platform) + `\.tar$`)
	entries, _ := os.ReadDir(filepath.Join(i.Cache, checksFolder))
	newest := ""
	for _, entry := range entries {
		if version := i.cachedBundleVersion(pattern, entry.Name()); newer(strings.TrimPrefix(version, "v"), strings.TrimPrefix(newest, "v")) {
			newest = version
		}
	}
	return newest
}

// cachedBundleVersion is the version of the bundle the cache folder name
// holds, or "" when it is none. It marks no folder used, so a prune still
// deletes old bundles.
func (i *Installer) cachedBundleVersion(pattern *regexp.Regexp, name string) string {
	match := pattern.FindStringSubmatch(name)
	if match == nil || !exists(filepath.Join(i.Cache, checksFolder, name, bundle.Program)) {
		return ""
	}
	return match[1]
}

// bundledNames keeps each pinned check the bundle holds. The pins spread
// the "*" pin over the per-check index, which still names retired checks.
func bundledNames(pins []CheckPin, got InstalledBundle) []string {
	held := got.Index.Names()
	var names []string
	for _, pin := range pins {
		if slices.Contains(held, pin.Name) {
			names = append(names, pin.Name)
		}
	}
	return names
}

// bundleSet returns a cache folder linking fitness-check-<name> to the
// bundle program for each of names, for FITNESS_CHECKS_DIR. Started by such
// a name, the program runs that check, so scripts calling it keep working.
func bundleSet(cache, program string, names []string) (string, error) {
	sorted := slices.Sorted(slices.Values(names))
	dir := filepath.Join(cache, checkSetsFolder, contentHash([]byte(program+"\n"+strings.Join(sorted, "\n"))))
	used(dir)
	if exists(dir) {
		return dir, nil
	}
	staged, err := os.MkdirTemp(cache, "check-set-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staged)
	if err := linkNames(staged, program, sorted); err != nil {
		return "", err
	}
	return dir, publishSet(staged, dir)
}

// linkNames links fitness-check-<name> in dir to program for each of names.
func linkNames(dir, program string, names []string) error {
	for _, name := range names {
		link := checkkit.BinPrefix + name
		if !binaryPattern.MatchString(link) {
			return fmt.Errorf("unsafe check name %q", name)
		}
		if err := os.Symlink(program, filepath.Join(dir, link)); err != nil {
			return err
		}
	}
	return nil
}

// DefaultPin is the major a repo with no pin gets. It is current, or the newest
// older one while the checks repo has released no bundle of current.
func (i *Installer) DefaultPin(ctx context.Context, current int) string {
	index, err := i.bundleIndex(ctx)
	if err != nil {
		return fmt.Sprintf("v%d", current)
	}
	for major := current; major >= 0; major-- {
		if index.Majors[strconv.Itoa(major)] != "" {
			return fmt.Sprintf("v%d", major)
		}
	}
	return fmt.Sprintf("v%d", current)
}

// ListsBundle reports whether the release index, fresh, recorded or
// embedded, lists a bundle of the checks.
func (i *Installer) ListsBundle(ctx context.Context) bool {
	index, err := i.readIndex(ctx)
	return err == nil && index.Bundle != nil
}

// LinkedBundle is the bundle program path links to and its index, when
// path is a link to a checks bundle the cache holds.
func LinkedBundle(path string) (InstalledBundle, bool) {
	target, ok := bundleTarget(path)
	if !ok {
		return InstalledBundle{}, false
	}
	index, err := readIndex(filepath.Join(filepath.Dir(target), bundle.IndexFile))
	if err != nil || index.Format != bundle.Format {
		return InstalledBundle{}, false
	}
	return InstalledBundle{Program: target, Index: index}, true
}

// bundleTarget is the bundle program path links to, and whether it links
// to one.
func bundleTarget(path string) (string, bool) {
	target, err := filepath.EvalSymlinks(path)
	return target, err == nil && target != path && filepath.Base(target) == bundle.Program
}

// BundleKey names the newest bundle of each major the release index data
// lists, such as bundle-1.4.0, or "" for none. A CI cache key holding it
// changes only when a bundle does.
func BundleKey(data []byte) string {
	index, err := decodeIndexBytes(data)
	if err != nil || index.Bundle == nil || len(index.Bundle.Majors) == 0 {
		return ""
	}
	var versions []string
	for _, major := range slices.Sorted(maps.Keys(index.Bundle.Majors)) {
		versions = append(versions, index.Bundle.Majors[major])
	}
	return "bundle-" + strings.Join(versions, "-")
}
