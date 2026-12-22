package prartifact

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Marker ends the comment that goes with or stands in for the artifact named name, so a
// later publish edits it. An agent's account writes the comment, so the marker
// stays out of checkkit.MarkerPrefix, which only the bots may use.
func Marker(name string) string { return "<!-- fitness-artifact:" + name + " -->" }

// Comment is one comment on a pull request.
type Comment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	URL  string `json:"html_url"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

// PublishOrComment publishes d on pr and returns its link. While artifacts are
// unavailable, one marked comment holds a Markdown page instead.
func PublishOrComment(ctx context.Context, pr PR, d Document) (link string, err error) {
	d, err = ready(ctx, pr, d)
	if err != nil {
		return "", err
	}
	a, err := put(ctx, pr, d)
	switch {
	case err == nil:
		return a.URL, retire(ctx, pr, d.Name, a.URL)
	case d.HTML || !errors.Is(err, ErrUnavailable):
		return "", err
	}
	c, commentErr := writeComment(ctx, pr, d)
	return c.URL, commentErr
}

// PublishWithComment publishes d on pr and keeps one marked comment beside it.
// Its text is note's for the page's link, or for no link when GitHub refuses
// artifacts, and the comment alone is then enough.
func PublishWithComment(ctx context.Context, pr PR, d Document, note func(link string) string) (link string, err error) {
	d, err = ready(ctx, pr, d)
	if err != nil {
		return "", err
	}
	a, pageErr := put(ctx, pr, d)
	c, commentErr := writeComment(ctx, pr, Document{Name: d.Name, Body: note(a.URL)})
	if commentErr == nil && errors.Is(pageErr, ErrUnavailable) {
		return c.URL, nil
	}
	return cmp.Or(a.URL, c.URL), half(a, c, pageErr, commentErr)
}

// half names which of a page and its comment was written, when one failed.
func half(a Artifact, c Comment, pageErr, commentErr error) error {
	switch {
	case pageErr != nil && commentErr != nil:
		return errors.Join(pageErr, commentErr)
	case pageErr != nil:
		return fmt.Errorf("the comment is written at %s, but the page is not published: %w", c.URL, pageErr)
	case commentErr != nil:
		return fmt.Errorf("the page is published at %s, but its comment is not written: %w", a.URL, commentErr)
	}
	return nil
}

// Moved opens a comment that only points at its page.
const Moved = "This page is now at "

// retire points the comment that stood in for the artifact named name at its
// page, link, so it never shows an old state.
func retire(ctx context.Context, pr PR, name, link string) error {
	c, found, err := ownComment(ctx, pr, name)
	moved := Moved + link
	if err != nil || !found || strings.HasPrefix(c.Body, moved) {
		return err
	}
	_, err = saveComment(ctx, pr, c, Document{Name: name, Body: moved})
	return err
}

// ReadComment returns the comment on pr that stands in for the artifact named
// name, and false when there is none. Anyone can type the marker, so author
// names the login that must have written it; empty takes any.
func ReadComment(ctx context.Context, pr PR, name, author string) (Comment, bool, error) {
	all, err := pages[Comment](ctx, fmt.Sprintf("repos/%s/issues/%d/comments?per_page=100", pr.Repo, pr.Number))
	if err != nil {
		return Comment{}, false, fmt.Errorf("reading the comments on %s: %w", pr.URL(), err)
	}
	i := slices.IndexFunc(all, func(c Comment) bool { return c.standsFor(name, author) })
	if i < 0 {
		return Comment{}, false, nil
	}
	return all[i], true, nil
}

// standsFor reports whether author wrote c for the artifact named name. The
// marker must end c, so a comment that quotes it never counts.
func (c Comment) standsFor(name, author string) bool {
	return strings.HasSuffix(strings.TrimSpace(c.Body), Marker(name)) && wrote(author, c.User.Login)
}

// viewer is the login gh is signed in as. GraphQL also answers an app's
// token, which REST refuses.
func viewer(ctx context.Context) (string, error) {
	var v struct {
		Data struct {
			Viewer struct {
				Login string `json:"login"`
			} `json:"viewer"`
		} `json:"data"`
	}
	err := decoded(ctx, &v, nil, "graphql", "-f", "query={viewer{login}}")
	if err == nil && v.Data.Viewer.Login == "" {
		err = errors.New("GitHub named no signed-in account")
	}
	return v.Data.Viewer.Login, err
}

// ownComment is ReadComment for the signed-in account's comment.
func ownComment(ctx context.Context, pr PR, name string) (Comment, bool, error) {
	author, err := viewer(ctx)
	if err != nil {
		return Comment{}, false, fmt.Errorf("reading the signed-in account: %w", err)
	}
	return ReadComment(ctx, pr, name, author)
}

// writeComment posts or edits the comment that stands in for d.
func writeComment(ctx context.Context, pr PR, d Document) (Comment, error) {
	c, _, err := ownComment(ctx, pr, d.Name)
	if err != nil {
		return Comment{}, err
	}
	return saveComment(ctx, pr, c, d)
}

// saveComment writes d over c, or posts it when c has no ID yet.
func saveComment(ctx context.Context, pr PR, c Comment, d Document) (Comment, error) {
	method, path := "POST", fmt.Sprintf("repos/%s/issues/%d/comments", pr.Repo, pr.Number)
	if c.ID != 0 {
		method, path = "PATCH", fmt.Sprintf("repos/%s/issues/comments/%d", pr.Repo, c.ID)
	}
	body := map[string]any{"body": fitted(d.Body) + "\n\n" + Marker(d.Name)}
	if err := decoded(ctx, &c, body, "-X", method, path); err != nil {
		return Comment{}, fmt.Errorf("writing the %s comment on %s: %w", d.Name, pr.URL(), err)
	}
	return c, nil
}

// maxComment keeps a body and its marker under GitHub's 65,536 characters.
const maxComment = 65_000

// fitted is body cut to a comment's length, saying so when it was cut.
func fitted(body string) string {
	if text := []rune(body); len(text) > maxComment {
		body = string(text[:maxComment]) + "\n\nThe rest does not fit in a comment."
	}
	return strings.TrimRight(body, "\n")
}
