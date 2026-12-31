package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/metadata"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// mcpTool is a GitHub MCP tool that posts a body: the checks GitHub gives
// it, and whether that body is an issue's.
type mcpTool struct {
	checks []string
	issue  bool
}

// mcpTools are the GitHub MCP server's posting tools, by the name after the
// server's prefix.
var mcpTools = map[string]mcpTool{
	"add_issue_comment":                     {checks: metadata.CommentChecks},
	"add_comment_to_pending_review":         {checks: metadata.CommentChecks},
	"add_reply_to_pull_request_comment":     {checks: metadata.CommentChecks},
	"create_pull_request_review":            {checks: metadata.CommentChecks},
	"create_and_submit_pull_request_review": {checks: metadata.CommentChecks},
	"submit_pending_pull_request_review":    {checks: metadata.CommentChecks},
	"pull_request_review_write":             {checks: metadata.CommentChecks},
	"create_pull_request":                   {checks: metadata.PRBodyChecks},
	"update_pull_request":                   {checks: metadata.PRBodyChecks},
	"create_issue":                          {issue: true},
	"update_issue":                          {issue: true},
	"issue_write":                           {issue: true},
}

// mcpInput is the part of a GitHub MCP tool's input that holds what it
// posts and where. Each field is read alone, so one of another type in some
// other tool never fails the hook.
type mcpInput struct {
	Body, Owner, Repo, Title string
	Labels                   []string
	Comments                 []string
	// texts is every text the input holds, but for its repo and title.
	texts shellWord
}

// mcpReads matches the GitHub MCP tools that only read.
var mcpReads = regexp.MustCompile(`^(get|list|search|download)_|_read$`)

// mcpPosts is the post a GitHub MCP tool would make, or none for another
// server's tool or one with no text.
func mcpPosts(in claudeHookInput) []ghPost {
	name := gitHubTool(in.Tool)
	if name == "" || mcpReads.MatchString(name) {
		return nil
	}
	input := readMCPInput(in.raw)
	post := ghPost{whole: input.whole(), dir: in.Cwd, repo: input.repo()}
	if tool, ok := mcpTools[name]; ok {
		post.checks, post.doc, post.parts = tool.checksFor(input), tool.docFor(input), input.parts(name)
	}
	if post.whole.empty() {
		return nil
	}
	return []ghPost{post}
}

// gitHubTool is a GitHub MCP tool's name after its server's prefix, or ""
// for any other tool.
func gitHubTool(tool string) string {
	server, name, _ := strings.Cut(strings.TrimPrefix(tool, "mcp__"), "__")
	if !strings.HasPrefix(tool, "mcp__") || !strings.Contains(server, "github") {
		return ""
	}
	return name
}

// parts are the bodies the tool named name posts: its own, then each review
// line comment's.
func (input mcpInput) parts(name string) []postPart {
	own := postPart{subject: "the " + strings.ReplaceAll(name, "_", " ") + " body", text: input.Body}
	return slices.DeleteFunc(append([]postPart{own}, composeParts(nil, input.Comments)...), emptyPart)
}

// whole is every text the tool publishes. One that names no repo never posts
// to the folder's own.
func (input mcpInput) whole() wholePost {
	whole := wholePost{elsewhere: input.repo() == ""}
	if input.Title != "" {
		whole.title = &shellWord{text: input.Title, known: true}
	}
	if input.texts.text != "" {
		whole.texts = []shellWord{input.texts}
	}
	return whole
}

// repo is the owner/repo the tool posts to, or "" when it names none.
func (input mcpInput) repo() string {
	if input.Owner == "" || input.Repo == "" {
		return ""
	}
	return strings.ToLower(input.Owner + "/" + input.Repo)
}

// checksFor is the checks the tool's body gets: an issue's by its kind label
// or title, else the tool's own.
func (tool mcpTool) checksFor(input mcpInput) []string {
	if !tool.issue {
		return tool.checks
	}
	return kindChecks(cleanKinds(append(slices.Clone(input.Labels), titleKind.FindString(input.Title))))
}

// docFor is the virtual path GitHub judges the tool's body at. It is an
// issue's by its kind label or title, a PR's, or a comment's.
func (tool mcpTool) docFor(input mcpInput) string {
	switch {
	case tool.issue:
		return kindDoc(cleanKinds(append(slices.Clone(input.Labels), titleKind.FindString(input.Title))))
	case slices.Equal(tool.checks, metadata.PRBodyChecks):
		return checkkit.PullBodyPath
	}
	return checkkit.CommentBodyPath
}

// readMCPInput reads the fields of an MCP tool's input the hook judges,
// leaving out any of another type.
func readMCPInput(raw []byte) mcpInput {
	var event struct {
		Input map[string]json.RawMessage `json:"tool_input"`
	}
	_ = json.Unmarshal(raw, &event)
	var input mcpInput
	for key, field := range map[string]*string{"body": &input.Body, "owner": &input.Owner, "repo": &input.Repo, "title": &input.Title} {
		_ = json.Unmarshal(event.Input[key], field)
	}
	for _, key := range []string{"owner", "repo", "title"} {
		delete(event.Input, key)
	}
	rest, _ := json.Marshal(event.Input)
	input.texts = jsonTexts(shellWord{text: string(rest), known: true})
	_ = json.Unmarshal(event.Input["labels"], &input.Labels)
	var comments []struct {
		Body string `json:"body"`
	}
	_ = json.Unmarshal(event.Input["comments"], &comments)
	for _, c := range comments {
		input.Comments = append(input.Comments, c.Body)
	}
	return input
}
