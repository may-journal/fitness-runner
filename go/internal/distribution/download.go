package distribution

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

const maxArchiveBytes = 256 << 20
const maxMetadataBytes = 1 << 20

// lookupTimeout bounds the latest release lookup and the hash manifest, so a
// network that drops traffic delays a commit by seconds, not minutes.
const lookupTimeout = 5 * time.Second

// announce prints the host a read asks and its timeout, so a network
// wait is never silent. A check install stays quiet and names only a slow,
// retried or failed download.
func (i *Installer) announce(client *http.Client, what string, request *http.Request) {
	if i.quiet {
		return
	}
	fmt.Fprintf(i.Log, "fitness: asking %s for %s (gives up after %s)\n", request.URL.Host, what, client.Timeout)
}

// fetch reads the small file at url through the lookup client, trying again
// as retried allows.
func (i *Installer) fetch(ctx context.Context, what, url string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	i.announce(i.Lookup, what, request)
	var data []byte
	err = retried(ctx, i.Lookup, "the read of "+what, func(client *http.Client) (err error) {
		data, err = read(client, request, limit)
		return err
	})
	return data, err
}

// retried runs try, a request through client, trying again after what mayPass
// allows. A client that drops crawling downloads gets the tries of triesOf.
func retried(ctx context.Context, client *http.Client, what string, try func(*http.Client) error) error {
	judged := func(once func() error) func() (bool, error) {
		return func() (bool, error) {
			err := once()
			return err != nil && mayPass(err), err
		}
	}
	if client.Transport != http.RoundTripper(dropCrawls{}) {
		return checkkit.Retry(ctx, what, judged(func() error { return try(client) }))
	}
	err := checkkit.RetryAfter(ctx, what, crawlWaits, judged(triesOf(client, try)))
	if errors.Is(err, errCrawled) {
		return fmt.Errorf("%s gave up after %d tries: %w", what, len(crawlWaits)+1, err)
	}
	return err
}

// mayPass reports whether err is a crawl, or a 5xx, a 429 or a dropped
// connection that checkkit.Transient names. A silent server or index is not
// asked twice, so a hook stays quick.
func mayPass(err error) bool {
	var timeout interface{ Timeout() bool }
	if errors.Is(err, errUnanswered) || errors.As(err, &timeout) && timeout.Timeout() {
		return false
	}
	return errors.Is(err, errCrawled) || checkkit.Transient(err.Error())
}

// read sends request through client and reads at most limit bytes of an
// HTTP 200 answer.
func read(client *http.Client, request *http.Request, limit int64) ([]byte, error) {
	response, err := open(client, request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := readBounded(response.Body, limit)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", request.URL, err)
	}
	return data, nil
}

// download reads the bundle asset at url through the two-minute client,
// trying again as retried allows.
func (i *Installer) download(ctx context.Context, url, asset string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	i.announce(i.Client, asset, request)
	var data []byte
	err = retried(ctx, i.Client, "the download of "+asset, func(client *http.Client) (err error) {
		data, err = i.downloadOnce(client, request, asset)
		return err
	})
	return data, err
}

// downloadOnce sends request once, printing the asset's size before the
// body is read.
func (i *Installer) downloadOnce(client *http.Client, request *http.Request, asset string) ([]byte, error) {
	response, err := open(client, request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if !i.quiet {
		fmt.Fprintf(i.Log, "fitness: downloading %s (%s)\n", asset, size(response.ContentLength))
	}
	return readBounded(response.Body, maxArchiveBytes)
}

// open sends request through client and returns a response that answered
// HTTP 200, or an error naming the URL.
func open(client *http.Client, request *http.Request) (*http.Response, error) {
	url := request.URL.String()
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("download %s: HTTP %d", url, response.StatusCode)
	}
	return response, nil
}

// size is a byte count in megabytes, or "size unknown" when the server sent
// no length.
func size(bytes int64) string {
	if bytes < 0 {
		return "size unknown"
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
}

// errTooLarge marks a download over its size limit, which no retry changes.
var errTooLarge = errors.New("download exceeds")

func readBounded(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w %d bytes", errTooLarge, limit)
	}
	return data, nil
}

func (i *Installer) resolveVersion(ctx context.Context, version string) (string, error) {
	switch {
	case version == "latest":
		return i.resolveLatest(ctx)
	case majorPin.MatchString(version):
		return i.resolveMajor(ctx, strings.TrimPrefix(version, "v"))
	}
	return normalizeVersion(version)
}

// majorPin is a major version such as v1, which .fitnessrc.json's
// engineVersion may name. A leading zero names no release.
var majorPin = regexp.MustCompile(`^v?(0|[1-9][0-9]*)$`)

// resolveMajor is the newest release of major GitHub gives, else the newest
// one installed.
func (i *Installer) resolveMajor(ctx context.Context, major string) (string, error) {
	newest, err := i.newestOfMajor(ctx, major)
	if err == nil {
		return newest, nil
	}
	if installed := i.newestInstalled(major); installed != "" {
		return installed, nil
	}
	return "", fmt.Errorf("no release of major v%s is listed or installed: %w", major, err)
}

// newestOfMajor is the latest release when it is of major, else the newest
// release of major that GitHub lists.
func (i *Installer) newestOfMajor(ctx context.Context, major string) (string, error) {
	latest, err := i.resolveLatest(ctx)
	if err != nil || ofMajor(latest, major) {
		return latest, err
	}
	return i.newestListed(ctx, major)
}

func (i *Installer) expectedHash(ctx context.Context, version, asset string) (string, error) {
	if version == i.Version && i.Hashes[i.Platform] != "" {
		return checkedHash(i.Hashes[i.Platform])
	}
	data, err := i.fetch(ctx, checksumName, i.assetURL(version, checksumName), maxMetadataBytes)
	if err != nil {
		return "", err
	}
	return manifestHash(string(data), asset)
}

func manifestHash(manifest, asset string) (string, error) {
	var matches []string
	scanner := bufio.NewScanner(strings.NewReader(manifest))
	for scanner.Scan() {
		matches = appendMatch(matches, scanner.Text(), asset)
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("expected one checksum for %s, got %d", asset, len(matches))
	}
	return checkedHash(matches[0])
}

func appendMatch(matches []string, line, asset string) []string {
	fields := strings.Fields(line)
	if len(fields) == 2 && fields[1] == asset {
		return append(matches, fields[0])
	}
	return matches
}

func checkedHash(hash string) (string, error) {
	if !hashPattern.MatchString(hash) {
		return "", fmt.Errorf("invalid SHA-256 hash %q", hash)
	}
	return hash, nil
}

func contentHash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func (i *Installer) assetURL(version, name string) string {
	return i.ReleaseURL + "/download/" + ReleaseTag(version) + "/" + name
}

// defaultClient downloads bundles, waiting on a self-hosted runner as long as
// its patientClient does.
func defaultClient() *http.Client {
	client := &http.Client{Timeout: 2 * time.Minute, Transport: dropCrawls{}}
	if os.Getenv(downloadsDirEnv) != "" {
		client.Timeout = patientClient.Timeout
	}
	return client
}
func lookupClient() *http.Client { return &http.Client{Timeout: lookupTimeout} }

var legacyReleaseVersion = regexp.MustCompile(`^0\.[0-9]{8}\.[0-9]+$`)

// ReleaseTag keeps date-based releases on their historical module tag prefix.
func ReleaseTag(version string) string {
	if legacyReleaseVersion.MatchString(version) {
		return "go/v" + version
	}
	return "v" + version
}
