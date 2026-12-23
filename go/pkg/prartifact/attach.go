package prartifact

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The largest files GitHub's own artifact extension uploads. A plan may allow
// less, which GitHub then refuses.
const (
	MaxImageBytes = 10 << 20
	MaxVideoBytes = 100 << 20
)

// Attachment is one image or video to show on a page.
type Attachment struct {
	// Path is the local file.
	Path string
	// Caption is the text above the file; empty is the file's name.
	Caption string
}

// mediaTypes maps each file extension GitHub takes to its content type.
var mediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".svg": "image/svg+xml",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
}

// contentType is the file's content type, or "" when GitHub takes no such file.
func (a Attachment) contentType() string {
	return mediaTypes[strings.ToLower(filepath.Ext(a.Path))]
}

// video reports whether the file is a video.
func (a Attachment) video() bool { return strings.HasPrefix(a.contentType(), "video/") }

// caption is the text above the file, on one line.
func (a Attachment) caption() string {
	if text := strings.Join(strings.Fields(a.Caption), " "); text != "" {
		return text
	}
	return filepath.Base(a.Path)
}

// CheckAttachments says why each file that cannot upload cannot, one line per
// file, or nil when all can.
func CheckAttachments(files []Attachment) error {
	var refused []error
	for _, a := range files {
		refused = append(refused, a.check())
	}
	return errors.Join(refused...)
}

// check says why one file cannot upload.
func (a Attachment) check() error {
	info, err := os.Stat(a.Path)
	switch {
	case err != nil:
		return err
	case a.contentType() == "":
		return fmt.Errorf("%s is no image or video GitHub takes", a.Path)
	case !info.Mode().IsRegular() || info.Size() == 0:
		return fmt.Errorf("%s holds no file data", a.Path)
	}
	return a.fits(info.Size())
}

// fits says when size is over the limit for the file's kind.
func (a Attachment) fits(size int64) error {
	limit := int64(MaxImageBytes)
	if a.video() {
		limit = MaxVideoBytes
	}
	if size > limit {
		return fmt.Errorf("%s is %.1f MB, over the %d MB limit", a.Path, float64(size)/(1<<20), limit>>20)
	}
	return nil
}

// markdown shows the uploaded file under its caption. GitHub plays a video
// whose bare link is a paragraph of its own.
func (a Attachment) markdown(link string) string {
	if a.video() {
		return a.caption() + "\n\n" + link
	}
	alt := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(a.caption())
	return a.caption() + "\n\n![" + alt + "](" + link + ")"
}

// attach uploads d's files in order and returns its body with each one below.
// A failure never wraps ErrUnavailable: a 404 may mean a missing permission,
// and a comment without its files would hide that.
func attach(ctx context.Context, pr PR, repoID int64, d Document) (string, error) {
	body := d.Body
	for _, a := range d.Attachments {
		link, err := upload(ctx, pr, repoID, a)
		if err != nil {
			return "", fmt.Errorf("uploading %s, which needs artifacts and a token that can write the repo's contents: %w", a.Path, err)
		}
		body = strings.TrimRight(body, "\n") + "\n\n" + a.markdown(link) + "\n"
	}
	return body, nil
}

// upload sends one file and returns its link.
func upload(ctx context.Context, pr PR, repoID int64, a Attachment) (string, error) {
	query := url.Values{
		"name": {filepath.Base(a.Path)}, "content_type": {a.contentType()}, "repository_id": {strconv.FormatInt(repoID, 10)},
	}
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		token, err := reserve(ctx, pr, repoID, a)
		if err != nil {
			return "", err
		}
		query.Set("upload_token", token)
	}
	var asset struct {
		URL string `json:"url"`
	}
	err := decoded(ctx, &asset, nil, "-X", "POST", "-H", "Content-Type: application/octet-stream", "--input", a.Path,
		"https://uploads.github.com/user-attachments/assets?"+query.Encode())
	if err == nil && asset.URL == "" {
		err = errors.New("GitHub returned no link for the file")
	}
	return asset.URL, err
}

// reserve asks for the token an Actions job must send with one upload.
func reserve(ctx context.Context, pr PR, repoID int64, a Attachment) (string, error) {
	info, err := os.Stat(a.Path)
	if err != nil {
		return "", err
	}
	var grant struct {
		Token string `json:"upload_token"`
	}
	payload := map[string]any{"name": filepath.Base(a.Path), "size": info.Size(), "content_type": a.contentType()}
	err = decoded(ctx, &grant, payload, "-X", "POST", fmt.Sprintf("repositories/%d/pulls/%d/artifacts/attachment-uploads", repoID, pr.Number))
	if err == nil && grant.Token == "" {
		err = errors.New("GitHub returned no upload token")
	}
	return grant.Token, err
}
