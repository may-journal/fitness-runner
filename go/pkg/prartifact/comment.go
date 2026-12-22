package prartifact

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Marker ends the comment that stands in for the artifact named name, so a
// later publish edits it instead of posting another.
func Marker(name string) string { return "<!-- fitness:artifact:" + name + " -->" }

// Comment is one comment on a pull request.
type Comment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	URL  string `json:"html_url"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

// PublishOrComment publishes d on pr and returns its link. Where artifacts are
// unavailable, one marked comment holds a Markdown page instead.
func PublishOrComment(ctx context.Context, pr PR, d Document) (link string, err error) {
	d, err = ready(ctx, pr, d)
	if err != nil {
		return "", err
	}
	a, err := put(ctx, pr, d)
	if d.HTML || !errors.Is(err, ErrUnavailable) {
		return a.URL, err
	}
	c, commentErr := writeComment(ctx, pr, d)
	if commentErr != nil {
		return "", errors.Join(err, commentErr)
	}
	return c.URL, nil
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
	return strings.HasSuffix(strings.TrimSpace(c.Body), Marker(name)) && (author == "" || login(c.User.Login) == login(author))
}

// login is name in one spelling, since GraphQL may leave out the [bot] REST
// ends an app's login with.
func login(name string) string { return strings.TrimSuffix(strings.ToLower(name), "[bot]") }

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

// writeComment posts or edits the comment that stands in for d.
func writeComment(ctx context.Context, pr PR, d Document) (Comment, error) {
	author, err := viewer(ctx)
	if err != nil {
		return Comment{}, err
	}
	c, found, err := ReadComment(ctx, pr, d.Name, author)
	if err != nil {
		return c, err
	}
	method, path := "POST", fmt.Sprintf("repos/%s/issues/%d/comments", pr.Repo, pr.Number)
	if found {
		method, path = "PATCH", fmt.Sprintf("repos/%s/issues/comments/%d", pr.Repo, c.ID)
	}
	body := strings.TrimRight(d.Body, "\n") + "\n\n" + Marker(d.Name)
	if err := decoded(ctx, &c, map[string]any{"body": body}, "-X", method, path); err != nil {
		return c, fmt.Errorf("writing the %s comment on %s: %w", d.Name, pr.URL(), err)
	}
	return c, nil
}
