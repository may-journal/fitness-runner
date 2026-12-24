// cspell:ignore Typeflag
package distribution

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/bundle"
)

// bundlesFolder holds each check bundle a run downloaded, by repo, version
// and platform.
const bundlesFolder = "check-bundles"

// bundleRepoPattern matches the owner/name of the repo that releases a
// bundle.
var bundleRepoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// bundleVersionPattern matches a bundle's exact version, such as v1.2.3.
var bundleVersionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// InstalledBundle is a check bundle in the cache: its program and index.
type InstalledBundle struct {
	Program string
	Index   bundle.Index
	// Downloaded is true when this install downloaded the bundle, and false
	// when the cache held it.
	Downloaded bool
}

// BundleError says what is wrong with a bundle a repo names, or nil.
func BundleError(repo, version string) error {
	switch {
	case !repoName(repo):
		return fmt.Errorf("bundles names repo %q; use owner/name", repo)
	case !bundleVersionPattern.MatchString(version):
		return fmt.Errorf("bundles names %s at %q; use an exact release such as v1.2.3", repo, version)
	}
	return nil
}

// repoName reports whether repo is an owner/name with no . or .. part, so
// its cache path stays in the cache.
func repoName(repo string) bool {
	return bundleRepoPattern.MatchString(repo) && !slices.ContainsFunc(strings.Split(repo, "/"), func(part string) bool {
		return strings.Trim(part, ".") == ""
	})
}

// InstallBundle returns the cached bundle of repo at version, or downloads
// it once with the run's token, checks its SHA-256 and caches it.
func (i *Installer) InstallBundle(ctx context.Context, repo, version string) (InstalledBundle, error) {
	if err := BundleError(repo, version); err != nil {
		return InstalledBundle{}, err
	}
	dir := filepath.Join(i.Cache, bundlesFolder, filepath.FromSlash(repo), version, i.Platform)
	if b, err := readBundle(dir, version); err == nil {
		return b, nil
	}
	if err := i.downloadBundle(ctx, repo, version, dir); err != nil {
		return InstalledBundle{}, err
	}
	b, err := readBundle(dir, version)
	b.Downloaded = true
	return b, err
}

// downloadBundle downloads this platform's archive of repo's bundle at
// version, verified, and unpacks it into dir.
func (i *Installer) downloadBundle(ctx context.Context, repo, version, dir string) error {
	if i.offline() {
		return fmt.Errorf("GitHub did not answer, so bundle %s %s does not download", repo, version)
	}
	asset := bundle.Asset(version, i.Platform)
	data, err := i.verifiedBundle(ctx, repo, bundle.TagPrefix+version, asset)
	if err != nil {
		return err
	}
	if err := unpackBundle(data, dir); err != nil {
		return fmt.Errorf("%s: %w", asset, err)
	}
	return nil
}

// readBundle reads the bundle cached in dir, failing unless its index is of
// this Format and version.
func readBundle(dir, version string) (InstalledBundle, error) {
	program := filepath.Join(dir, bundle.Program)
	if !cachedProgram(program) {
		return InstalledBundle{}, errors.New("not cached")
	}
	index, err := readIndex(filepath.Join(dir, bundle.IndexFile))
	if err != nil {
		return InstalledBundle{}, err
	}
	return InstalledBundle{Program: program, Index: index}, indexError(index, version)
}

// readIndex reads a bundle's index file.
func readIndex(path string) (bundle.Index, error) {
	var index bundle.Index
	data, err := readCacheFile(path, maxMetadataBytes)
	if err == nil {
		err = json.Unmarshal(data, &index)
	}
	return index, err
}

// indexError says why index is not the one of a bundle at version that this
// fitness reads, or nil.
func indexError(index bundle.Index, version string) error {
	switch {
	case index.Format != bundle.Format:
		return fmt.Errorf("its index is format %d, but this fitness reads format %d; update fitness", index.Format, bundle.Format)
	case index.Version != version:
		return fmt.Errorf("its index says version %s, not %s", index.Version, version)
	}
	return nil
}

// releaseAsset is one file a release holds, as the releases API lists it.
type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// verifiedBundle downloads asset and its SHA-256 file from repo's release
// tag, failing unless they match.
func (i *Installer) verifiedBundle(ctx context.Context, repo, tag, asset string) ([]byte, error) {
	token := githubToken(ctx)
	assets, err := i.releaseAssets(ctx, repo, tag, token)
	if err != nil {
		return nil, err
	}
	want, err := i.bundleHash(ctx, assets, asset, token)
	if err != nil {
		return nil, fmt.Errorf("release %s of %s: %w", tag, repo, err)
	}
	return i.verified(want, asset, func() ([]byte, error) {
		if !i.quiet {
			fmt.Fprintf(i.Log, "fitness: downloading bundle %s from %s\n", asset, repo)
		}
		return i.assetBytes(ctx, i.Client, assets[asset], token, maxArchiveBytes)
	})
}

// ErrChecksum marks a download whose bytes miss the SHA-256 its release
// lists. A run then tells tampering from a network failure.
var ErrChecksum = errors.New("checksum mismatch")

// matching is err, else a mismatch when data's SHA-256 is not want.
func matching(data []byte, err error, want, asset string) error {
	if err == nil && contentHash(data) != want {
		return fmt.Errorf("%w for %s", ErrChecksum, asset)
	}
	return err
}

// bundleHash is the SHA-256 asset's own SHA-256 file holds, failing when
// the release holds either file not.
func (i *Installer) bundleHash(ctx context.Context, assets map[string]string, asset, token string) (string, error) {
	for _, name := range []string{asset, asset + ".sha256"} {
		if assets[name] == "" {
			return "", fmt.Errorf("holds no %s", name)
		}
	}
	sum, err := i.assetBytes(ctx, i.Lookup, assets[asset+".sha256"], token, maxMetadataBytes)
	if err != nil {
		return "", err
	}
	return checkedHash(firstField(string(sum)))
}

// releaseAssets maps each asset name of repo's release tag to its API URL.
func (i *Installer) releaseAssets(ctx context.Context, repo, tag, token string) (map[string]string, error) {
	url := apiRoot() + "/repos/" + repo + "/releases/tags/" + tag
	data, err := i.authorized(ctx, i.Lookup, url, "application/vnd.github+json", token, maxMetadataBytes)
	if err != nil {
		return nil, fmt.Errorf("read release %s of %s: %w%s", tag, repo, err, tokenHint(token))
	}
	var release struct {
		Assets []releaseAsset `json:"assets"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return nil, fmt.Errorf("read release %s of %s: %w", tag, repo, err)
	}
	assets := map[string]string{}
	for _, a := range release.Assets {
		assets[a.Name] = a.URL
	}
	return assets, nil
}

// tokenHint names the missing token after a failed read, since a private
// repo answers 404 to a read without one.
func tokenHint(token string) string {
	if token != "" {
		return ""
	}
	return "; a private repo's bundle needs GH_TOKEN or GITHUB_TOKEN"
}

// assetBytes downloads one release asset through the API.
func (i *Installer) assetBytes(ctx context.Context, client *http.Client, url, token string, limit int64) ([]byte, error) {
	return i.authorized(ctx, client, url, "application/octet-stream", token, limit)
}

// authorized reads url as accept through client, signed with token when
// one is at hand, trying again as retried allows.
func (i *Installer) authorized(ctx context.Context, client *http.Client, url, accept, token string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", accept)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	var data []byte
	err = retried(ctx, client, "the read of "+url, func(client *http.Client) (err error) {
		data, err = read(client, request, limit)
		return err
	})
	return data, err
}

// apiRoot is GITHUB_API_URL, as GitHub jobs set it, else api.github.com.
func apiRoot() string {
	if root := strings.TrimRight(os.Getenv("GITHUB_API_URL"), "/"); root != "" {
		return root
	}
	return "https://api.github.com"
}

// unpackBundle writes the program and index a bundle archive holds into
// dir, through a staged folder renamed into place.
func unpackBundle(data []byte, dir string) error {
	files, err := bundleFiles(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	staged, err := os.MkdirTemp(filepath.Dir(dir), ".bundle-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	if err := writeBundle(staged, files); err != nil {
		return err
	}
	_ = os.RemoveAll(dir)
	return publishSet(staged, dir)
}

// writeBundle writes the program and index into dir.
func writeBundle(dir string, files map[string][]byte) error {
	if err := writeAtomicMode(filepath.Join(dir, bundle.Program), files[bundle.Program], 0o755); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, bundle.IndexFile), files[bundle.IndexFile])
}

// bundleFiles reads the program and index from a bundle archive, failing
// when either is missing.
func bundleFiles(data []byte) (map[string][]byte, error) {
	files := map[string][]byte{}
	reader := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return files, missingFile(files)
		}
		if err = keepMember(files, reader, header, err); err != nil {
			return nil, err
		}
	}
}

// keepMember reads the program or index at header into files, passing on
// err from reading the header.
func keepMember(files map[string][]byte, reader *tar.Reader, header *tar.Header, err error) error {
	if err != nil || !bundleMember(header) {
		return err
	}
	files[header.Name], err = readBounded(reader, maxCheckBytes)
	return err
}

// bundleMember reports whether header is the program or the index.
func bundleMember(header *tar.Header) bool {
	return header.Typeflag == tar.TypeReg && (header.Name == bundle.Program || header.Name == bundle.IndexFile)
}

// missingFile names the program or index files lacks, or nil.
func missingFile(files map[string][]byte) error {
	for _, name := range []string{bundle.Program, bundle.IndexFile} {
		if files[name] == nil {
			return fmt.Errorf("holds no %s", name)
		}
	}
	return nil
}
