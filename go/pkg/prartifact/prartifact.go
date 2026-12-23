// Package prartifact publishes, reads and lists pull request artifacts, the
// pages on a pull request's Artifacts tab, through GitHub's REST API.
//
// An artifact belongs to the account that published it. Publishing the same
// name again replaces the page, so a name such as "status" holds one page
// however often it changes.
//
// Every call runs gh, which brings the login. Where GitHub refuses artifacts,
// Publish returns an error that wraps ErrUnavailable, and PublishOrComment
// edits one marked comment instead.
package prartifact

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrUnavailable marks a call GitHub refused because the repo or the token
// cannot use artifacts.
var ErrUnavailable = errors.New("pull request artifacts are unavailable")

// PR names one pull request on github.com.
type PR struct {
	// Repo is its owner/name.
	Repo string
	// Number is its number in Repo.
	Number int
}

// prURL matches a pull request's link, with any tab or anchor after it.
var prURL = regexp.MustCompile(`^https://github\.com/([\w.-]+/[\w.-]+)/pull/(\d+)(?:[/?#].*)?$`)

// ParsePR reads text as a pull request link, or as a number in repo. A link
// needs no repo.
func ParsePR(text, repo string) (PR, error) {
	if m := prURL.FindStringSubmatch(text); m != nil {
		repo, text = m[1], m[2]
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return PR{}, fmt.Errorf("%q is no pull request number or https://github.com link", text)
	}
	if repo == "" {
		return PR{}, fmt.Errorf("pull request %d needs a repo; pass its full link", n)
	}
	return PR{Repo: repo, Number: n}, nil
}

// URL is the pull request's page.
func (pr PR) URL() string { return fmt.Sprintf("https://github.com/%s/pull/%d", pr.Repo, pr.Number) }

// TabURL is the pull request's Artifacts tab.
func (pr PR) TabURL() string { return pr.URL() + "/artifacts" }

// path is a REST path under the pull request.
func (pr PR) path(rest string) string {
	return fmt.Sprintf("repos/%s/pulls/%d%s", pr.Repo, pr.Number, rest)
}

// Pull is what a page says about its pull request.
type Pull struct {
	// Head is the full ID of its head commit.
	Head string
	// Draft is true while it is a draft.
	Draft bool
	// repoID is the REST ID of the repo uploads go to.
	repoID int64
}

// Look reads pr's head commit and draft state.
func Look(ctx context.Context, pr PR) (Pull, error) {
	var v struct {
		Draft bool `json:"draft"`
		Head  struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Repo struct {
				ID int64 `json:"id"`
			} `json:"repo"`
		} `json:"base"`
	}
	if err := decoded(ctx, &v, nil, pr.path("")); err != nil {
		return Pull{}, fmt.Errorf("reading %s: %w", pr.URL(), err)
	}
	return Pull{Head: v.Head.SHA, Draft: v.Draft, repoID: v.Base.Repo.ID}, nil
}

// Artifact is one published page, at its current version.
type Artifact struct {
	Number int    `json:"number"`
	Name   string `json:"name"`
	// Body is the whole page, which Read and Publish fill in and List leaves
	// out, since one page can hold megabytes.
	Body string `json:"body"`
	// Commit is the full ID of the commit the version is tied to, or "".
	Commit    string    `json:"commit_oid"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Creator   struct {
		Login string `json:"login"`
	} `json:"creator"`
	// URL is the artifact's own page.
	URL string `json:"-"`
}

// Document is a page to publish.
type Document struct {
	// Name is the artifact's name. GitHub allows letters, digits, spaces,
	// periods, hyphens and underscores.
	Name string
	// Body is the page, as Markdown unless HTML is set.
	Body string
	// HTML publishes Body as an HTML page, which takes no attachments. An
	// artifact keeps the type it was first published with.
	HTML bool
	// Commit is the full ID of the commit the page is about; empty is the
	// pull request's head.
	Commit string
	// Attachments upload with the page and show below Body, in order.
	Attachments []Attachment
}

// check says why d cannot publish, before anything uploads.
func (d Document) check() error {
	switch {
	case strings.TrimSpace(d.Name) == "":
		return errors.New("the artifact has no name")
	case strings.TrimSpace(d.Body) == "":
		return fmt.Errorf("the %s artifact has an empty body", d.Name)
	case d.HTML && len(d.Attachments) > 0:
		return fmt.Errorf("the %s artifact is HTML, which takes no attachments", d.Name)
	}
	return CheckAttachments(d.Attachments)
}

// Publish creates or replaces the signed-in account's artifact named d.Name
// on pr. An upload cannot be undone, so every file is checked first.
func Publish(ctx context.Context, pr PR, d Document) (Artifact, error) {
	d, err := ready(ctx, pr, d)
	if err != nil {
		return Artifact{}, err
	}
	return put(ctx, pr, d)
}

// ready checks d, fills in its commit, and uploads its attachments into its
// body.
func ready(ctx context.Context, pr PR, d Document) (Document, error) {
	if err := d.check(); err != nil {
		return d, err
	}
	pull, err := Look(ctx, pr)
	if err != nil {
		return d, err
	}
	if d.Commit == "" {
		d.Commit = pull.Head
	}
	d.Body, err = attach(ctx, pr, pull.repoID, d)
	d.Attachments = nil
	return d, err
}

// put sends d, whose attachments are already in its body.
func put(ctx context.Context, pr PR, d Document) (Artifact, error) {
	kind := "generic"
	if d.HTML {
		kind = "embedded_html"
	}
	payload := map[string]any{"type": kind, "body": d.Body, "commit_oid": d.Commit}
	var a Artifact
	if err := decoded(ctx, &a, payload, "-X", "PUT", pr.path("/artifacts/"+url.PathEscape(d.Name))); err != nil {
		return Artifact{}, fmt.Errorf("publishing the %s artifact on %s: %w", d.Name, pr.URL(), refusal(err))
	}
	return a.on(pr), nil
}

// on fills in the artifact's link, which the API leaves out.
func (a Artifact) on(pr PR) Artifact {
	a.URL = fmt.Sprintf("%s/%d", pr.TabURL(), a.Number)
	return a
}

// List returns the newest version of every artifact on pr, whichever commit
// it is tied to, in number order and without its body.
func List(ctx context.Context, pr PR) ([]Artifact, error) {
	return list(ctx, pr, "all")
}

// ListAt returns each artifact on pr as it stood for commit, a full ID, and
// without its body. GitHub also lists versions tied to no commit.
func ListAt(ctx context.Context, pr PR, commit string) ([]Artifact, error) {
	return list(ctx, pr, commit)
}

// listFields keeps the bodies out of what gh prints for a list.
const listFields = "[.[] | {number, name, commit_oid, created_at, updated_at, creator: {login: .creator.login}}]"

// list reads the artifacts GitHub selects for commit.
func list(ctx context.Context, pr PR, commit string) ([]Artifact, error) {
	all, err := pages[Artifact](ctx, pr.path("/artifacts?per_page=100&commit_oid="+url.QueryEscape(commit)), "--jq", listFields)
	if err != nil {
		return nil, fmt.Errorf("listing the artifacts on %s: %w", pr.URL(), refusal(err))
	}
	for i := range all {
		all[i] = all[i].on(pr)
	}
	return all, nil
}

// Own returns the signed-in account's artifact named name on pr at its newest
// version, without its body. It returns false when there is none.
func Own(ctx context.Context, pr PR, name string) (Artifact, bool, error) {
	all, err := List(ctx, pr)
	all = slices.DeleteFunc(all, func(a Artifact) bool { return a.Name != name })
	if err != nil || len(all) == 0 {
		return Artifact{}, false, err
	}
	author, err := viewer(ctx)
	if err != nil {
		return Artifact{}, false, fmt.Errorf("reading the signed-in account: %w", err)
	}
	i := slices.IndexFunc(all, func(a Artifact) bool { return wrote(author, a.Creator.Login) })
	if i < 0 {
		return Artifact{}, false, nil
	}
	return all[i], true, nil
}

// Read returns the newest version of author's artifact named name on pr, with
// its body, and false when there is none. Each account has its own artifact of
// a name, so an empty author takes the one any account updated last.
func Read(ctx context.Context, pr PR, name, author string) (Artifact, bool, error) {
	all, err := List(ctx, pr)
	all = slices.DeleteFunc(all, func(a Artifact) bool { return a.Name != name || !wrote(author, a.Creator.Login) })
	if err != nil || len(all) == 0 {
		return Artifact{}, false, err
	}
	newest := slices.MaxFunc(all, func(a, b Artifact) int { return a.UpdatedAt.Compare(b.UpdatedAt) })
	if err := decoded(ctx, &newest, nil, pr.path(fmt.Sprintf("/artifacts/%d?per_page=1", newest.Number)), "--jq", ".artifact"); err != nil {
		return Artifact{}, false, fmt.Errorf("reading the %s artifact on %s: %w", name, pr.URL(), err)
	}
	return newest.on(pr), true, nil
}

// wrote reports whether login is author's, or any when author is empty. An
// author given without the [bot] that ends an app's login also names the app.
func wrote(author, login string) bool {
	return author == "" || strings.EqualFold(author, login) || strings.EqualFold(author+"[bot]", login)
}
