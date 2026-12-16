package release

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// maxPublishedBytes bounds one published asset, a bundle being the largest.
const maxPublishedBytes = 256 << 20

// publishedClient gives up on a stalled download, so the retry tries again.
var publishedClient = &http.Client{Timeout: 30 * time.Second}

// VerifyPublished downloads the published checksums and each asset
// release.json lists. It fails unless each matches the release PR's hash, and
// prints one line to w when all do.
func (c Config) VerifyPublished(ctx context.Context, w io.Writer) error {
	metadata, err := c.Metadata()
	if err != nil {
		return err
	}
	start, base := time.Now(), publishedBase(metadata.Version)
	sums, err := downloadPublished(ctx, base+"checksums.txt")
	if err != nil {
		return err
	}
	for _, asset := range metadata.Assets {
		if err := verifyPublishedAsset(ctx, base, asset, string(sums)); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(w, "fitness-release verify-published: %d published assets and their checksums match the release PR's build (%s)\n",
		len(metadata.Assets), time.Since(start).Round(time.Millisecond))
	return err
}

// verifyPublishedAsset fails unless the published checksums and the
// downloaded asset both give the hash the release PR built.
func verifyPublishedAsset(ctx context.Context, base string, asset Asset, sums string) error {
	if listed := listedHash(sums, asset.Name); listed != asset.Hash {
		return fmt.Errorf("published checksums give %s %q, but the release PR built %s", asset.Name, listed, asset.Hash)
	}
	data, err := downloadPublished(ctx, base+asset.Name)
	if err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != asset.Hash {
		return fmt.Errorf("published %s hashes %s, but the release PR built %s", asset.Name, got, asset.Hash)
	}
	return nil
}

// listedHash is the hash the checksums list for name, or "" for none.
func listedHash(sums, name string) string {
	scanner := bufio.NewScanner(strings.NewReader(sums))
	for scanner.Scan() {
		if fields := strings.Fields(scanner.Text()); len(fields) == 2 && fields[1] == name {
			return fields[0]
		}
	}
	return ""
}

// publishedBase is where the release of version publishes its assets, on the
// server and repo the Actions run names.
func publishedBase(version string) string {
	server, repo := os.Getenv("GITHUB_SERVER_URL"), os.Getenv("GITHUB_REPOSITORY")
	if server == "" {
		server = "https://github.com"
	}
	if repo == "" {
		repo = "may-journal/fitness-runner"
	}
	return server + "/" + repo + "/releases/download/" + distribution.ReleaseTag(version) + "/"
}

// downloadPublished reads url, trying again after a 5xx, a 429 or a dropped
// connection.
func downloadPublished(ctx context.Context, url string) ([]byte, error) {
	var data []byte
	err := checkkit.Retry(ctx, "the download of "+url, func() (bool, error) {
		var err error
		data, err = downloadOnce(ctx, url)
		return mayPass(ctx, err), err
	})
	return data, err
}

// mayPass reports whether err may pass on its own. That is a transient
// answer, or a stall past publishedClient's limit while ctx still runs.
func mayPass(ctx context.Context, err error) bool {
	var stalled net.Error
	return err != nil && (checkkit.Transient(err.Error()) || errors.As(err, &stalled) && stalled.Timeout() && ctx.Err() == nil)
}

// downloadOnce reads url once, failing on any answer but HTTP 200.
func downloadOnce(ctx context.Context, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := publishedClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP %d", url, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxPublishedBytes))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	return data, nil
}
