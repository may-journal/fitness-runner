package metadata

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/mdx"
)

// Each expression finds one way Markdown shows an image: inline, by a
// reference to a link defined elsewhere, and as HTML.
var (
	inlineImage = regexp.MustCompile(`!\[(?:\\.|[^\[\]\\]|\[(?:\\.|[^\[\]\\])*\])*\]\(\s*<?([^)\s>]+)`)
	imageLabel  = regexp.MustCompile(`!\[([^\]]*)\](?:\[([^\]]*)\])?`)
	labelTarget = regexp.MustCompile(`(?m)^ {0,3}\[([^\]]+)\]:\s*<?([^\s>]+)`)
	mediaTag    = regexp.MustCompile(`(?i)<(?:img|source|video)\s(?:"[^"]*"|'[^']*'|[^'">])*>`)
	mediaSource = regexp.MustCompile(`(?i)\s(src|srcset|poster)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	sizedLink   = regexp.MustCompile(`(?:^|[\s,])((?:https?:)?//[^\s,]+)`)
)

// fullLink splits a link that names a host into that host and the path. It
// takes any path, since a browser opens one url.Parse refuses.
var fullLink = regexp.MustCompile(`(?i)^(?:https?:)?//(?:[^/?#@]*@)?([^/?#:]+)[^/?#]*([^?#]*)`)

// ownHosts serve images only to people GitHub lets in, or serve its avatars
// and icons.
var ownHosts = []string{"private-user-images.githubusercontent.com", "avatars.githubusercontent.com", "github.githubassets.com"}

// badgeHosts serve status badges and buttons, never anyone's upload.
var badgeHosts = []string{
	"img.shields.io", "badgen.net", "badge.fury.io", "codecov.io", "coveralls.io", "cursor.com",
	"dependabot-badges.githubapp.com",
}

// workflowBadge matches the path of a workflow's badge on GitHub.
var workflowBadge = regexp.MustCompile(`^/[^/]+/[^/]+/(?:actions/)?workflows/[^/]+/badge\.svg$`)

// imageErrors fails a private repo's PR whose body or comments embed an image
// from a public host. It skips comments by known bots, which no one can fix.
func imageErrors(t target, gh aftereffect.Client) []string {
	if !t.Private {
		return nil
	}
	errs := publicImages("the PR body", t.Body, gh)
	comments, err := gh.PRComments(t.Number)
	if err != nil {
		return append(errs, readFailure(fmt.Sprintf("cannot read the comments of PR #%d: %v; check gh authentication and network access, then retry", t.Number, err), err))
	}
	ignored := ignoredAuthors()
	for _, c := range comments {
		if skipReason(c, ignored) == "" {
			errs = append(errs, publicImages("the comment "+c.Comment.URL, c.Body, gh)...)
		}
	}
	return errs
}

// commentJudgments judges a comment by its kind and its images. A new comment
// starts no pr-check, so its images are judged as it posts.
func commentJudgments(t target, gh aftereffect.Client, b blobChecker) []string {
	errs := commentLinks(t, gh, b)
	if t.Private && strings.Contains(t.Comment.URL, "/pull/") {
		errs = append(errs, publicImages("this comment", t.Body, gh)...)
	}
	return errs
}

// publicImages names each image in text that a public host serves. where says
// what holds the text.
func publicImages(where, text string, gh aftereffect.Client) []string {
	var errs []string
	for _, link := range embeddedImages(text) {
		public, err := servedPublicly(link, gh)
		switch {
		case err != nil:
			errs = append(errs, readFailure(fmt.Sprintf("cannot tell whether the image %s in %s is public: %v", link, where, err), err))
		case public:
			errs = append(errs, fmt.Sprintf("%s embeds %s, which anyone can open, while this repo is private; show it with `fitness media publish` or a GitHub attachment, then rerun pr-check", where, link))
		}
	}
	return errs
}

// embeddedImages are the links of the images text shows, each once. Code and
// HTML comments show none.
func embeddedImages(text string) []string {
	text = mdx.Shown(text)
	var links []string
	for _, m := range inlineImage.FindAllStringSubmatch(text, -1) {
		links = append(links, m[1])
	}
	links = slices.Concat(links, referencedImages(text), taggedImages(text))
	slices.Sort(links)
	return slices.Compact(links)
}

// referencedImages are the links of images written as `![alt][label]`.
func referencedImages(text string) []string {
	targets := map[string]string{}
	for _, m := range labelTarget.FindAllStringSubmatch(text, -1) {
		targets[strings.ToLower(m[1])] = m[2]
	}
	var links []string
	for _, m := range imageLabel.FindAllStringSubmatch(text, -1) {
		label := m[2]
		if label == "" {
			label = m[1]
		}
		if link, ok := targets[strings.ToLower(label)]; ok {
			links = append(links, link)
		}
	}
	return links
}

// taggedImages are the links of HTML images and videos.
func taggedImages(text string) []string {
	var links []string
	for _, tag := range mediaTag.FindAllString(text, -1) {
		for _, m := range mediaSource.FindAllStringSubmatch(tag, -1) {
			links = append(links, sourceLinks(m[1], m[2]+m[3]+m[4])...)
		}
	}
	return links
}

// sourceLinks are the links one attribute holds. A srcset holds several, and
// only those that name a host matter.
func sourceLinks(name, value string) []string {
	if !strings.EqualFold(name, "srcset") {
		return []string{strings.TrimSpace(value)}
	}
	var links []string
	for _, m := range sizedLink.FindAllStringSubmatch(value, -1) {
		links = append(links, m[1])
	}
	return links
}

// servedPublicly reports whether anyone can open the image at link. An image
// in a repo is as public as the repo is.
func servedPublicly(link string, gh aftereffect.Client) (bool, error) {
	m := fullLink.FindStringSubmatch(link)
	if m == nil || harmless(strings.ToLower(m[1])) {
		return false, nil
	}
	repo, onGitHub := imageRepo(strings.ToLower(m[1]), m[2])
	if !onGitHub {
		return true, nil
	}
	if repo == "" {
		return false, nil
	}
	return publicRepo(repo, gh)
}

// harmless reports whether host serves only badges, or images GitHub guards.
func harmless(host string) bool {
	return slices.Contains(ownHosts, host) || slices.Contains(badgeHosts, host)
}

// publicRepo reports whether anyone can read repo. The PR's own is private.
func publicRepo(repo string, gh aftereffect.Client) (bool, error) {
	if strings.EqualFold(repo, gh.Repo()) {
		return false, nil
	}
	return gh.Public(repo)
}

// imageRepo is the owner/name of the repo that holds the image at file on
// host, or "" when no repo does. It is false for a host outside GitHub.
func imageRepo(host, file string) (string, bool) {
	switch host {
	case GitHubHost(), "raw.githubusercontent.com":
		return pathRepo(file), true
	case "media.githubusercontent.com":
		return pathRepo(strings.TrimPrefix(file, "/media")), true
	}
	return "", false
}

// pathRepo is the owner/name that opens a GitHub path. It is "" for an
// attachment, an avatar or a workflow's badge.
func pathRepo(file string) string {
	parts := strings.Split(strings.Trim(file, "/"), "/")
	if len(parts) < 2 || parts[0] == "user-attachments" || workflowBadge.MatchString(file) {
		return ""
	}
	return parts[0] + "/" + parts[1]
}
