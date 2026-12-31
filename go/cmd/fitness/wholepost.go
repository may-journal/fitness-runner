package main

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// wholePost is everything a post would publish: its title and each other
// text. The checks that declare checkkit.PostPath judge it as one.
type wholePost struct {
	// title is nil for a post that sends none.
	title *shellWord
	texts []shellWord
	// elsewhere marks a post that never goes to the folder's own repo, such
	// as a gist.
	elsewhere bool
}

// empty reports whether the post publishes no text.
func (w wholePost) empty() bool {
	return w.title == nil && len(w.texts) == 0
}

// unread reports whether the shell builds some of the post's text.
func (w wholePost) unread() bool {
	return w.title != nil && !w.title.known || slices.ContainsFunc(w.texts, func(t shellWord) bool { return !t.known })
}

// post is the target the checks read, for a post going to repo.
func (w wholePost) post(repo string) checkkit.Post {
	post := checkkit.Post{Repo: repo, Text: w.text(), Unread: w.unread()}
	if w.title != nil {
		post.Title = w.title.text
	}
	return post
}

// text is every text but the title, one below the other.
func (w wholePost) text() string {
	var texts []string
	for _, t := range w.texts {
		texts = append(texts, t.text)
	}
	return strings.Join(texts, "\n")
}

// wholePart judges a whole post with the checks that declare its target. It
// is false for a post with no text, and when no check declares the target.
func (post ghPost) wholePart() (postPart, bool) {
	if post.whole.empty() {
		return postPart{}, false
	}
	root, names := postChecks(postRoot(post.dir, post.repo))
	if len(names) == 0 {
		return postPart{}, false
	}
	text, _ := json.Marshal(post.whole.post(post.target()))
	return postPart{subject: "this GitHub post", text: string(text), root: root, args: targetArgs(checkkit.PostPath, names)}, true
}

// postChecks names the checks that declare a post's target in the repo at
// root, and that root. A repo whose checks can't be listed gets the org
// defaults, so a broken config never lets a post by.
func postChecks(root string) (string, []string) {
	names, err := targetChecksIn(root, checkkit.PostPath)
	if err != nil && root != "" {
		root = ""
		names, _ = targetChecksIn(root, checkkit.PostPath)
	}
	return root, names
}

// target is the owner/repo a post goes to, or "" when the call doesn't say.
func (post ghPost) target() string {
	switch {
	case post.repo == unknownRepo || post.repo == "" && post.whole.elsewhere:
		return ""
	case post.repo != "":
		return post.repo
	}
	return gitx.OriginSlug(post.dir)
}

// commandWhole reads the title, the body and the named files a gh command
// publishes.
func commandWhole(words []shellWord, call ghCall, kind ghKind, body []shellWord) wholePost {
	whole := wholePost{texts: body, elsewhere: kind.elsewhere}
	for i := range words {
		if _, value, ok := flagValue(words, i, kind.title); ok {
			whole.title = &value
		}
	}
	if kind.operands {
		whole.texts = append(whole.texts, operandTexts(words, call)...)
	}
	return whole
}

// gistValueFlags are the flags of gh gist create that take a value.
var gistValueFlags = []string{"--desc", "-d", "--filename", "-f"}

// operandTexts are the texts of the files a new gist names.
func operandTexts(words []shellWord, call ghCall) []shellWord {
	var texts []shellWord
	for i := 0; i < len(words); i++ {
		width := asideWidth(words[i].text)
		if slices.Contains(gistValueFlags, words[i].text) {
			width = 2
		}
		if width > 0 {
			i += width - 1
			continue
		}
		text, ok := call.bodyFile(words[i].text)
		texts = append(texts, shellWord{text: text, known: ok && words[i].known})
	}
	return texts
}

// apiTextKeys are the fields a gh api call publishes as text. One the shell
// builds leaves the post unread, while any other such field does not.
var apiTextKeys = []string{"body", "title", "name", "description", "message", "commit_title", "commit_message", reviewCommentKey}

// mutation matches a GraphQL request that changes something.
var mutation = regexp.MustCompile(`\bmutation\b`)

// whole reads every text a gh api call sends. A GraphQL query sends none.
func (api apiCall) whole() wholePost {
	whole := wholePost{elsewhere: !strings.HasPrefix(strings.TrimPrefix(api.endpoint, "/"), "repos/")}
	if api.input != nil {
		whole.addInput(*api.input)
	}
	for _, f := range api.fields {
		whole.add(f)
	}
	if api.endpoint == "graphql" && !mutation.MatchString(whole.text()) {
		return wholePost{}
	}
	return whole
}

// add takes in one field of a gh api call, unless the shell builds one that
// publishes no text.
func (w *wholePost) add(f apiField) {
	switch {
	case f.key == "title":
		w.title = &f.value
	case f.value.known || slices.Contains(apiTextKeys, f.key):
		w.texts = append(w.texts, f.value)
	}
}

// addInput takes in a gh api call's --input JSON, whose title stays apart.
func (w *wholePost) addInput(input shellWord) {
	var object map[string]any
	if json.Unmarshal([]byte(input.text), &object) == nil {
		if title, ok := object["title"].(string); ok && input.known {
			w.title = &shellWord{text: title, known: true}
			delete(object, "title")
			rest, _ := json.Marshal(object)
			input.text = string(rest)
		}
	}
	w.texts = append(w.texts, jsonTexts(input))
}

// jsonTexts is every text in a JSON input, one below the other. An input that
// is no JSON is unknown.
func jsonTexts(input shellWord) shellWord {
	var value any
	if !input.known || json.Unmarshal([]byte(input.text), &value) != nil {
		return shellWord{}
	}
	return shellWord{text: strings.Join(textsIn(value), "\n"), known: true}
}

// textsIn lists every text in a JSON value, at any depth.
func textsIn(value any) []string {
	if text, ok := value.(string); ok {
		return []string{text}
	}
	var texts []string
	for _, item := range itemsOf(value) {
		texts = append(texts, textsIn(item)...)
	}
	return texts
}

// itemsOf lists what a JSON list holds, or an object by its sorted keys.
func itemsOf(value any) []any {
	items, _ := value.([]any)
	object, _ := value.(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(object)) {
		items = append(items, object[key])
	}
	return items
}
