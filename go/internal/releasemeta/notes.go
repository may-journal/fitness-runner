// cspell:ignore releasemeta
package releasemeta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/changelog"
)

// githubRelease is one release GitHub lists, published unless a draft.
type githubRelease struct {
	ID    int64  `json:"id"`
	Tag   string `json:"tag_name"`
	Draft bool   `json:"draft"`
}

// Notes is a release's description: the body of each entry file it ships,
// newest first, then a link to every commit since since. An empty since
// means the first release.
func Notes(entries []changelog.Entry, repo, since, tag string) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Body() + "\n\n")
	}
	if len(entries) == 0 && since != "" {
		b.WriteString("No changelog entries since " + since + ".\n\n")
	}
	if since == "" {
		fmt.Fprintf(&b, "[Commits](https://github.com/%s/commits/%s)\n", repo, tag)
	} else {
		fmt.Fprintf(&b, "[Compare view](https://github.com/%s/compare/%s...%s)\n", repo, since, tag)
	}
	return b.String()
}

// PublishNotes writes tag's release description from the entry files added
// since the last published release. It replaces only the description, and
// tag's own release may still be a draft.
func (c Client) PublishNotes(ctx context.Context, tag string) error {
	if tag == "" {
		return fmt.Errorf("GITHUB_REF_NAME is empty; run release-notes for a release tag")
	}
	id, since, err := c.releaseOf(ctx, tag)
	if err != nil {
		return err
	}
	entries, err := changelog.AddedSince(c.Root, since, tag)
	if err != nil {
		return err
	}
	data, _ := json.Marshal(map[string]string{"body": Notes(entries, c.Repo, since, tag)})
	_, err = c.api(ctx, "--method", "PATCH", fmt.Sprintf("repos/%s/releases/%d", c.Repo, id), "--input", "-", string(data))
	return err
}

// releaseOf is the ID of tag's GitHub release, and the newest earlier tag
// whose release is published, or "" when none is.
func (c Client) releaseOf(ctx context.Context, tag string) (id int64, since string, err error) {
	earlier, err := changelog.EarlierTags(c.Root, tag)
	if err != nil {
		return 0, "", err
	}
	releases, err := c.releases(ctx)
	if err != nil {
		return 0, "", err
	}
	at := slices.IndexFunc(releases, func(r githubRelease) bool { return r.Tag == tag })
	if at < 0 {
		return 0, "", fmt.Errorf("no GitHub release for %s; Release Please creates it when the release PR merges", tag)
	}
	return releases[at].ID, newestPublished(earlier, releases), nil
}

// releases lists every release of the repo, and the drafts the token may see.
func (c Client) releases(ctx context.Context) ([]githubRelease, error) {
	out, err := c.api(ctx, "--paginate", "--jq", ".[] | {id, tag_name, draft}", "repos/"+c.Repo+"/releases?per_page=100")
	if err != nil {
		return nil, fmt.Errorf("GitHub could not list the releases of %s, so the last published one is unknown: %w", c.Repo, err)
	}
	var releases []githubRelease
	for lines := json.NewDecoder(bytes.NewReader(out)); ; {
		var r githubRelease
		if err := lines.Decode(&r); err == io.EOF {
			return releases, nil
		} else if err != nil {
			return nil, fmt.Errorf("GitHub's list of the releases of %s is not JSON: %w", c.Repo, err)
		}
		releases = append(releases, r)
	}
}

// newestPublished is the first of tags, newest first, whose release is
// published, or "" when none is. A tag GitHub lists no release for is skipped.
func newestPublished(tags []string, releases []githubRelease) string {
	at := slices.IndexFunc(tags, func(tag string) bool {
		return slices.ContainsFunc(releases, func(r githubRelease) bool { return r.Tag == tag && !r.Draft })
	})
	if at < 0 {
		return ""
	}
	return tags[at]
}
