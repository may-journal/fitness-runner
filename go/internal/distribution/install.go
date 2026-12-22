package distribution

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// Installer holds the release, transport, and cache settings, with Lookup
// giving up sooner than Client.
type Installer struct {
	Version, Platform, Cache, ReleaseURL, LatestURL string
	Hashes                                          map[string]string
	Client, Lookup                                  *http.Client
	// Unanswered is set once a release lookup got no answer, so the run
	// looks up nothing more and, unless it fills, downloads nothing.
	Unanswered bool
	// Fills is set when the run fills the cache, as every run under GitHub
	// Actions outside a hook and `fitness prefetch` do. The checks bundle
	// then downloads even after a lookup got no answer.
	Fills bool
	Log   io.Writer
	// quiet holds back the lines each lookup and download prints while a
	// check install runs, which prints one summary line instead.
	quiet bool
}

// offline reports whether the run asks GitHub nothing more: a lookup got no
// answer, and the run does not fill the cache.
func (i *Installer) offline() bool {
	return i.Unanswered && !i.Fills
}

func New(version, hashes string, log io.Writer) (*Installer, error) {
	platform, err := Platform(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	if err := conf.CheckSources(); err != nil {
		return nil, err
	}
	cache, err := CacheDir()
	if err != nil {
		return nil, err
	}
	return &Installer{Version: version, Hashes: ParseHashes(hashes), Platform: platform, Cache: cache, ReleaseURL: releaseRoot(), LatestURL: latestURL(), Client: defaultClient(), Lookup: lookupClient(), Fills: report.Enabled() && os.Getenv("FITNESS_INTERNAL_HOOK") == "", Log: log}, nil
}

func (i *Installer) Install(ctx context.Context, requested string) (string, error) {
	version, err := i.resolveVersion(ctx, requested)
	if err != nil {
		return "", err
	}
	top := "fitness-" + version + "-" + i.Platform
	digest, err := i.expectedHash(ctx, version, top+".tar.gz")
	if err != nil {
		return "", err
	}
	fmt.Fprintf(i.Log, "fitness: version=%s platform=%s sha256=%s\n", version, i.Platform, digest)
	bin, err := i.installBundle(ctx, version, top, digest)
	if err == nil && onePin(requested) {
		markRequested(filepath.Join(i.Cache, top+"-"+digest))
	}
	return bin, err
}

func (i *Installer) installBundle(ctx context.Context, version, top, digest string) (string, error) {
	key := filepath.Join(i.Cache, top+"-"+digest)
	// Marking the key as used keeps a prune from deleting it; a new key's
	// folder is made below.
	used(key)
	if path := recordedBundle(key); path != "" {
		return path, nil
	}
	if err := os.MkdirAll(key, 0700); err != nil {
		return "", err
	}
	data, err := i.archive(ctx, key, version, top+".tar.gz", digest)
	if err != nil {
		return "", err
	}
	return stageBundle(key, top, data)
}

func (i *Installer) archive(ctx context.Context, key, version, asset, digest string) ([]byte, error) {
	path := filepath.Join(key, "archive.tar.gz")
	if data, valid := cachedArchive(path, digest); valid {
		return data, nil
	}
	data, err := i.download(ctx, i.assetURL(version, asset), asset)
	if err != nil {
		return nil, err
	}
	if contentHash(data) != digest {
		return nil, fmt.Errorf("%w for %s", ErrChecksum, asset)
	}
	if err := writeAtomic(path, data); err != nil {
		return nil, err
	}
	return data, nil
}

func stageBundle(key, top string, data []byte) (string, error) {
	staged, err := os.MkdirTemp(key, "bundle-")
	if err != nil {
		return "", err
	}
	path, err := chooseBundle(key, staged, top, data)
	if path != staged {
		os.RemoveAll(staged)
	}
	return path, err
}

func chooseBundle(key, staged, top string, data []byte) (string, error) {
	hashes, err := extractArchive(data, staged, top)
	if err == nil {
		err = linkChecks(staged, hashes)
	}
	if err != nil {
		return "", err
	}
	if cached := currentBundle(key, hashes); cached != "" {
		// A bundle installed before hashes were recorded gets its record now.
		_ = recordHashes(key, filepath.Base(cached), hashes)
		return cached, nil
	}
	if err := recordHashes(key, filepath.Base(staged), hashes); err != nil {
		return "", err
	}
	return publishBundle(key, staged)
}

// onePin reports whether requested names one release, which a prune keeps,
// rather than latest or a major.
func onePin(requested string) bool {
	return requested != "latest" && !majorPin.MatchString(requested)
}
