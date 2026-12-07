package distribution

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// publishedSuffix ends the file beside a released check's program that holds
// the describe line its release published as <tag>.describe.json.
const publishedSuffix = ".describe.json"

// PublishedDescribe is the file beside the released program at program that
// holds its release's describe line. The runner reads it in place of asking
// the program, since the release printed it from this very build.
func PublishedDescribe(program string) string {
	return program + publishedSuffix
}

// startPublished starts reading the describe line release published for
// check name, once per program, and returns what saves it beside the
// program. An empty file records a release that published none.
func (i *Installer) startPublished(ctx context.Context, name string, release checkRelease) (save func()) {
	file := PublishedDescribe(i.checkPath(name, release))
	if exists(file) || i.Unanswered {
		return func() {}
	}
	type read struct {
		line    []byte
		settled bool
	}
	done := make(chan read, 1)
	go func() {
		line, settled := i.publishedLine(ctx, name, release)
		done <- read{line, settled}
	}()
	return func() {
		if r := <-done; r.settled {
			_ = writeAtomicMode(file, r.line, 0o600)
		}
	}
}

// publishedLine is check name's describe line release published, or nil
// when it published none or another check's. settled is false when the
// fetch failed for a reason a later install may not meet.
func (i *Installer) publishedLine(ctx context.Context, name string, release checkRelease) (line []byte, settled bool) {
	line, err := i.quietFetch(ctx, publishedURL(release))
	if err != nil {
		return nil, strings.HasSuffix(err.Error(), ": HTTP 404")
	}
	if !describes(line, name) {
		return nil, true
	}
	return line, true
}

// quietFetch reads the small file at url without announcing it, since it
// rides along with a check's install.
func (i *Installer) quietFetch(ctx context.Context, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return read(i.Lookup, request, maxMetadataBytes)
}

// publishedURL is where release publishes its describe line: beside its
// archive, named for its tag.
func publishedURL(release checkRelease) string {
	if release.URL == "" {
		return checksRoot + "/download/" + release.Tag + "/" + release.Tag + publishedSuffix
	}
	return release.URL[:strings.LastIndex(release.URL, "/")+1] + release.Tag + publishedSuffix
}

// describes reports whether line is check name's describe line.
func describes(line []byte, name string) bool {
	var d checkkit.Describe
	return json.Unmarshal(line, &d) == nil && d.Name == name
}

// ReadPublished is the describe line published beside the released program
// at bin, through any link to it, and whether there is one.
func ReadPublished(bin string) ([]byte, bool) {
	real, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return nil, false
	}
	line, err := readCacheFile(PublishedDescribe(real), maxMetadataBytes)
	return line, err == nil && len(line) > 0
}
