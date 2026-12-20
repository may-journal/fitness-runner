// cspell:ignore Typeflag
package distribution

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// checksRoot is where fitness-checks publishes one release per check and
// version, each with one tar and one SHA-256 file per platform.
const checksRoot = "https://github.com/may-journal/fitness-checks/releases"

// checkPrefix starts every check program's name and every check release tag.
const checkPrefix = "fitness-check-"

// maxCheckBytes bounds one check archive and the program inside it.
const maxCheckBytes = 128 << 20

// checkWorkers is how many check archives download side by side.
const checkWorkers = 8

// CheckPin is one check a repo installs and its pin: a major such as v1, or
// an exact release such as v1.2.3.
type CheckPin struct {
	Name, Pin string
}

// ParsePins reads the `<name> <pin>` lines `fitness check-versions` prints.
func ParsePins(text string) ([]CheckPin, error) {
	var pins []CheckPin
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' }) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("fitness check-versions printed %q, not `<name> <pin>`", line)
		}
		pins = append(pins, CheckPin{Name: fields[0], Pin: fields[1]})
	}
	return pins, nil
}

// InstallChecks installs the bundle the pins share, or, while the release
// index lists none, each pinned check from its own verified release. It
// returns a folder that holds exactly those programs, for FITNESS_CHECKS_DIR.
func (i *Installer) InstallChecks(ctx context.Context, pins []CheckPin) (string, error) {
	if i.offline() {
		return "", errors.New("GitHub did not answer the release lookup, so no check installs")
	}
	ctx, cancel := context.WithTimeout(ctx, installTotal)
	defer cancel()
	i.quiet = true
	defer func() { i.quiet = false }()
	if dir, err := i.installChecksBundle(ctx, pins); !errors.Is(err, errNoBundle) {
		return dir, err
	}
	return i.installEachPin(ctx, pins)
}

// installEachPin installs each pinned check from its own verified release,
// as before fitness-checks published a bundle.
func (i *Installer) installEachPin(ctx context.Context, pins []CheckPin) (string, error) {
	start := time.Now()
	releases, err := i.resolvePins(ctx, pins)
	if err != nil {
		return "", err
	}
	names, releases := i.released(pins, releases)
	paths, err := par.MapErr(ctx, len(releases), checkWorkers, func(ctx context.Context, k int) (string, error) {
		return i.installCheck(ctx, names[k], releases[k])
	})
	if err != nil {
		return "", err
	}
	dir, err := checkSet(i.Cache, paths, i.pinned)
	if err == nil {
		fmt.Fprintln(i.Log, "fitness: "+i.downloaded(start)+fmt.Sprintf("installed %d checks in %s", len(paths), dir))
	}
	return dir, err
}

// slowCheck is how long one check download may take before the install
// names it.
const slowCheck = 5 * time.Second

// downloaded says how many check archives the install since start
// downloaded and how long it took, or nothing when all were cached. The
// folder stays last on the line, where scripts read it.
func (i *Installer) downloaded(start time.Time) string {
	n := i.downloads.Load()
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("downloaded %d checks in %s and ", n, time.Since(start).Round(100*time.Millisecond))
}

// installTotal bounds a whole check install, so a slow network cannot hold a
// hook for long.
const installTotal = 5 * time.Minute

// released keeps each pin that resolved to a release, warning once for each
// one that did not, so that check does not run.
func (i *Installer) released(pins []CheckPin, releases []checkRelease) ([]string, []checkRelease) {
	var names []string
	var kept []checkRelease
	for k, release := range releases {
		if release.Tag == "" {
			fmt.Fprintf(i.Log, "fitness: warning: no release of check %s matches %s, so it does not run\n", pins[k].Name, pins[k].Pin)
			continue
		}
		names, kept = append(names, pins[k].Name), append(kept, release)
		i.pinned = append(i.pinned, pins[k])
	}
	return names, kept
}

// installCheck places check name's program from release, with the describe
// line its release published beside it, read beside the download.
func (i *Installer) installCheck(ctx context.Context, name string, release checkRelease) (string, error) {
	save := i.startPublished(ctx, name, release)
	program, err := i.placeProgram(ctx, name, release)
	if err == nil {
		save()
	}
	return program, err
}

// placeProgram returns the cached program of one check release, or downloads,
// verifies and caches it.
func (i *Installer) placeProgram(ctx context.Context, name string, release checkRelease) (string, error) {
	asset := i.asset(release)
	program := i.checkPath(name, release)
	if cachedProgram(program) {
		return program, nil
	}
	if i.offline() {
		return "", fmt.Errorf("GitHub did not answer, so %s does not download", asset)
	}
	data, err := i.verifiedCheck(ctx, release, asset)
	if err != nil {
		return "", err
	}
	binary, err := checkProgram(data, checkPrefix+name)
	if err != nil {
		return "", fmt.Errorf("%s: %w", asset, err)
	}
	return program, writeProgram(program, binary)
}

// asset is the archive name of release for this platform.
func (i *Installer) asset(release checkRelease) string {
	return release.Tag + "-" + i.Platform + ".tar"
}

// checkPath is where the cache keeps the program of check name's release.
func (i *Installer) checkPath(name string, release checkRelease) string {
	return filepath.Join(i.Cache, checksFolder, i.asset(release), checkPrefix+name)
}

// verifiedCheck downloads one check archive, failing unless it matches the
// SHA-256 the index gave or the release's own SHA-256 file holds.
func (i *Installer) verifiedCheck(ctx context.Context, release checkRelease, asset string) ([]byte, error) {
	url := cmp.Or(release.URL, checksRoot+"/download/"+release.Tag+"/"+asset)
	want, err := i.checkHash(ctx, release.SHA256, url, asset)
	if err != nil {
		return nil, err
	}
	data, err := i.timedDownload(ctx, url, asset)
	if err == nil && contentHash(data) != want {
		err = fmt.Errorf("checksum mismatch for %s", asset)
	}
	return data, err
}

// timedDownload downloads one check archive and counts it, naming it when it
// took longer than slowCheck.
func (i *Installer) timedDownload(ctx context.Context, url, asset string) ([]byte, error) {
	start := time.Now()
	data, err := i.download(ctx, url, asset)
	if took := time.Since(start); took > slowCheck {
		fmt.Fprintf(i.Log, "fitness: %s took %s to download\n", asset, took.Round(100*time.Millisecond))
	}
	if err == nil {
		i.downloads.Add(1)
	}
	return data, err
}

// checkHash is the index's SHA-256, else the one the release's SHA-256 file
// beside url holds.
func (i *Installer) checkHash(ctx context.Context, indexed, url, asset string) (string, error) {
	if indexed != "" {
		return checkedHash(indexed)
	}
	sum, err := i.fetch(ctx, asset+".sha256", url+".sha256", maxMetadataBytes)
	if err != nil {
		return "", err
	}
	hash, err := checkedHash(firstField(string(sum)))
	if err != nil {
		return "", fmt.Errorf("%s.sha256: %w", asset, err)
	}
	return hash, nil
}

// firstField is the first word of text, or "" when it has none.
func firstField(text string) string {
	if fields := strings.Fields(text); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

// checkProgram returns the one regular file named name in a check archive.
func checkProgram(data []byte, name string) ([]byte, error) {
	reader := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("holds no %s program", name)
		}
		if err != nil {
			return nil, err
		}
		if isProgram(header, name) {
			return readBounded(reader, maxCheckBytes)
		}
	}
}

// isProgram reports whether header is the regular file name.
func isProgram(header *tar.Header, name string) bool {
	return header.Typeflag == tar.TypeReg && header.Name == name
}

// writeProgram writes an executable program into its own cache folder,
// renaming it into place so a parallel install never sees half of it.
func writeProgram(path string, binary []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writeAtomicMode(path, binary, 0755)
}

// checkSet returns a cache folder linking exactly programs, recording the
// pin of each. Its name hashes their paths, so each selection of checks and
// versions gets its own.
func checkSet(cache string, programs []string, pins []CheckPin) (string, error) {
	sorted := slices.Sorted(slices.Values(programs))
	dir := filepath.Join(cache, checkSetsFolder, contentHash([]byte(strings.Join(sorted, "\n"))))
	used(dir)
	if !exists(dir) {
		if err := makeSet(cache, dir, sorted); err != nil {
			return "", err
		}
	}
	// Pins only keep releases from a prune, so a set they miss still works.
	_ = recordPins(dir, sorted, pins)
	return dir, nil
}

// makeSet stages a folder linking programs and publishes it as dir.
func makeSet(cache, dir string, programs []string) error {
	staged, err := os.MkdirTemp(cache, "check-set-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	if err := linkAll(staged, programs); err != nil {
		return err
	}
	return publishSet(staged, dir)
}

// recordPins adds each pin of a check among programs to the pins file beside
// set, as `<name> <pin>` lines. A prune keeps a release a repo pins exactly.
func recordPins(set string, programs []string, pins []CheckPin) error {
	lines := setPins(set)
	before := len(lines)
	for _, pin := range pins {
		line := pin.Name + " " + pin.Pin
		linked := slices.ContainsFunc(programs, func(program string) bool { return filepath.Base(program) == checkPrefix+pin.Name })
		if linked && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	if len(lines) == before {
		return nil
	}
	slices.Sort(lines)
	return writeAtomicMode(set+pinsSuffix, []byte(strings.Join(lines, "\n")+"\n"), 0600)
}

// setPins lists the `<name> <pin>` lines the pins file beside set records.
func setPins(set string) []string {
	data, _ := os.ReadFile(set + pinsSuffix)
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// linkAll links each program into dir under its own name.
func linkAll(dir string, programs []string) error {
	for _, program := range programs {
		if err := os.Symlink(program, filepath.Join(dir, filepath.Base(program))); err != nil {
			return err
		}
	}
	return nil
}

// publishSet renames a staged set into place, keeping one another install
// published first.
func publishSet(staged, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	if err := os.Rename(staged, dir); err != nil && !exists(dir) {
		return err
	}
	return nil
}

// exists reports whether path exists.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
