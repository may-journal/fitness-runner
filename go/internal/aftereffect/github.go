// Package aftereffect holds every GitHub reaction to a check's verdict, such as
// commenting, labeling or reopening, so checks stay pure judgments.
package aftereffect

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// Target is one issue or pull request a GitHub command judges, as the
// Actions event or the API returns it.
type Target struct {
	// ID is the issue's database id, which a duplicate close names.
	ID     int64  `json:"id"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	// Author is the login that opened a pull request, set by a live read.
	Author string `json:"author"`
	// CreatedAt is when the target was opened, as GitHub writes a time.
	CreatedAt string `json:"created_at"`
	// StateReason and ClosedAt are set on a closed issue's event payload.
	StateReason string `json:"state_reason"`
	ClosedAt    string `json:"closed_at"`
	// ClosedBy is the event sender who closed the issue.
	ClosedBy string `json:"-"`
	// Labels are the issue's label names, as a GitHub read lists them; the
	// event payload's label objects never fill them.
	Labels []string `json:"labelNames"`
	// EventLabels are the label objects an event payload carries; nil when
	// it carries none.
	EventLabels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	// Kind is the issue kind label the target is judged as, such as Plan.
	Kind string `json:"-"`
	// Gone marks an issue a read found deleted or moved away.
	Gone bool `json:"-"`
	// EntryFiles are a local branch's changed changelog entry files against
	// its PR base; nil reads them from GitHub.
	EntryFiles *[]FileChange `json:"-"`
	// Commits are a local branch's commits past its PR base; nil reads the
	// PR's commits from GitHub.
	Commits *[]string `json:"-"`
	// EntryFilesAt reads from git the entry files of a local branch's lower
	// PR at its head commit; nil reads them from GitHub.
	EntryFilesAt func(head string) ([]FileChange, error) `json:"-"`
	// Private is true on a PR in a private repo.
	Private bool `json:"private"`
	// Comment is set when the target is one comment on issue or PR Number.
	Comment *Comment `json:"-"`
	// Run is the run judging the target, which its verdict states; nil
	// leaves the last-run line out.
	Run *LastRun `json:"-"`
	// PullLinks is set when an event's issue is a PR, as GitHub marks one.
	PullLinks *struct{} `json:"pull_request"`
	// State is open or closed, as the event payload and the issue list
	// spell it.
	State string `json:"state"`
	// Parent is the issue's parent issue number, 0 for none, as the issue
	// list reads it; an event payload never sets it.
	Parent int `json:"parentNumber"`
	// Opener is the login that opened the issue, as REST spells it, when the
	// issue list reads it.
	Opener string `json:"opener"`
	// Dupes are the older issues dupe-check found the issue resembles, best
	// first; CloseDupe closes it as a duplicate of the first.
	Dupes     []Dupe `json:"-"`
	CloseDupe bool   `json:"-"`
}

// Dupe is an older issue a new one resembles, and how alike they read.
type Dupe struct {
	ID     int64
	Number int
	Score  float64
	// Open marks an older issue still open, the only kind a new one closes
	// as a duplicate of.
	Open bool
}

// FileChange is one file a pull request changes: its path, GitHub's status
// for it (added, modified, removed, renamed), and its unified diff.
type FileChange struct {
	Filename string `json:"filename"`
	Status   string `json:"status"`
	Patch    string `json:"patch"`
}

// Closer is the pull request whose merge closed an issue; both fields are
// empty when a person or a commit closed it.
type Closer struct {
	Author string `json:"author"`
	Merger string `json:"merger"`
}

// Verdict is one issue-check comment. ID is the REST id for edits; NodeID is
// the GraphQL id for hiding.
type Verdict struct {
	ID       int64  `json:"id"`
	NodeID   string `json:"nodeId"`
	Body     string `json:"body"`
	IsHidden bool   `json:"isHidden"`
	Author   author `json:"author"`
}

// author is a comment's writer as GraphQL reports it, where an app's login
// lacks the [bot] suffix REST gives.
type author struct {
	Login string `json:"login"`
	Type  string `json:"__typename"`
}

// rest is the login as REST and BotLogin spell it.
func (a author) rest() string {
	if a.Type == "Bot" {
		return a.Login + "[bot]"
	}
	return a.Login
}

// Effect is a command's reaction to one judged target; errs are the checks'
// findings, empty when the target passed.
type Effect func(gh Client, t Target, errs []string) error

// Client reaches one repository through the gh CLI.
type Client struct {
	repo   string
	ctx    context.Context
	issues map[int]*issueResult
	// mu guards issues, so callers may read issues in parallel.
	mu *sync.Mutex
	// heads holds the open pull requests' head commits once read. A nil
	// one makes the client read them each time.
	heads *headsResult
	// retry tries a read again after a failure that may pass. Only a
	// workflow client does, so a local push never waits out a dead network.
	retry bool
}

// issueResult is one cached issue read; once makes parallel callers of the
// same issue share a single read.
type issueResult struct {
	once   sync.Once
	body   string
	labels []string
	err    error
}

// headsResult is one cached read of the open pull requests' heads; once
// makes callers side by side share a single read.
type headsResult struct {
	once  sync.Once
	heads []PRHead
	err   error
}

// ReadOnlyClient shares a bounded context and caches issue reads for local
// judgments. Workflow clients retain their existing effects.
func ReadOnlyClient(ctx context.Context, repo string) Client {
	return Client{repo: repo, ctx: ctx, issues: map[int]*issueResult{}, mu: &sync.Mutex{}, heads: &headsResult{}}
}

// Seed records issue n as already read, so a ReadOnlyClient answers from it
// instead of GitHub. A client without a cache ignores it.
func (g Client) Seed(n int, body string, labels []string) {
	if g.issues == nil {
		return
	}
	r := g.entry(n)
	r.once.Do(func() { r.body, r.labels = body, labels })
}

// entry returns issue n's cache slot, adding an empty one.
func (g Client) entry(n int) *issueResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	r, ok := g.issues[n]
	if !ok {
		r = &issueResult{}
		g.issues[n] = r
	}
	return r
}

// NewClient targets the repository the workflow runs in.
func NewClient() (Client, error) {
	repo := os.Getenv("GITHUB_REPOSITORY")
	if repo == "" {
		return Client{}, fmt.Errorf("GITHUB_REPOSITORY is not set")
	}
	return Client{repo: repo, retry: true}, nil
}

// api runs `gh api` against a path under the repository.
func (g Client) api(args ...string) ([]byte, error) {
	args[len(args)-1] = "repos/" + g.repo + "/" + args[len(args)-1]
	return g.gh(append([]string{"api"}, args...)...)
}

// gh runs gh within the client's context, passing its stderr through, and
// classifies a failure with checkkit.GHErr.
func (g Client) gh(args ...string) ([]byte, error) {
	out, _, err := g.run(args...)
	return out, err
}

// run is gh returning stderr too, so callers classify a failure further. A
// workflow client tries a read again after a failure that may pass.
func (g Client) run(args ...string) ([]byte, string, error) {
	ctx := g.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	read := g.retry && reads(args)
	var o checkkit.Outcome
	_ = checkkit.Retry(ctx, "a GitHub read", func() (bool, error) {
		cmd := exec.CommandContext(ctx, "gh", args...)
		cmd.Stderr = os.Stderr
		o = checkkit.Exec(cmd)
		return read && o.SpawnErr == nil && checkkit.Transient(o.Stderr), o.Err
	})
	if err := checkkit.GHErr(ctx, o); err != nil {
		return nil, o.Stderr, err
	}
	return []byte(o.Stdout), o.Stderr, nil
}

// writeFlags are the gh api flags that name a method or send a body.
var writeFlags = []string{"-X", "--method", "--input"}

// fieldFlags send a field, which makes a REST call a POST but leaves a
// GraphQL query a read.
var fieldFlags = []string{"-f", "-F", "--field", "--raw-field"}

// reads reports whether a gh call only reads. It is a gh api call that
// names no method, runs no mutation and sends no field outside GraphQL.
func reads(args []string) bool {
	if !slices.Equal(args[:min(1, len(args))], []string{"api"}) || hasFlag(args, writeFlags) || slices.ContainsFunc(args, mutation) {
		return false
	}
	return slices.Contains(args, "graphql") || !hasFlag(args, fieldFlags)
}

// mutation reports whether a gh api argument sends a GraphQL mutation, or
// a query from a file that might hold one.
func mutation(arg string) bool {
	query, ok := strings.CutPrefix(arg, "query=")
	query = strings.TrimSpace(query)
	return ok && (strings.HasPrefix(query, "mutation") || strings.HasPrefix(query, "@"))
}

// hasFlag reports whether args hold one of flags.
func hasFlag(args, flags []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return slices.Contains(flags, a) })
}

// ErrIssueGone marks a GraphQL issue query that found no such issue in the
// repository, as after a transfer to another repo.
var ErrIssueGone = errors.New("the issue no longer exists in this repository")

// goneText is the stderr gh prints when a GraphQL repository.issue lookup finds no
// issue with that number.
const goneText = "could not resolve to an issue with the number of"

// issueQuery runs a GraphQL query on repository.issue, wrapping its error
// with ErrIssueGone when gh says the issue is gone. Only stderr is read, so
// comment text on stdout never counts.
func (g Client) issueQuery(args ...string) ([]byte, error) {
	out, stderr, err := g.run(args...)
	if err != nil && strings.Contains(strings.ToLower(stderr), goneText) {
		return nil, fmt.Errorf("%w: %w", ErrIssueGone, err)
	}
	return out, err
}

// goneREST reports whether a REST read's stderr says the issue is not there.
func goneREST(stderr string) bool {
	s := strings.ToLower(stderr)
	return strings.Contains(s, "http 404") || strings.Contains(s, "http 410")
}

// decodeLines decodes the --jq output of gh: one JSON object per line.
func decodeLines[T any](out []byte) ([]T, error) {
	var vals []T
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var v T
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		vals = append(vals, v)
	}
	return vals, nil
}

// Issue reads issue n's body and labels. A ReadOnlyClient reads each issue
// once, and is safe to call from several goroutines.
func (g Client) Issue(n int) (string, []string, error) {
	if g.issues == nil {
		return g.readIssue(n)
	}
	r := g.entry(n)
	r.once.Do(func() { r.body, r.labels, r.err = g.readIssue(n) })
	return r.body, r.labels, r.err
}

// IssueView is one issue with its comments, as `gh issue view` reads it.
type IssueView struct {
	URL      string         `json:"url"`
	Body     string         `json:"body"`
	Labels   []string       `json:"labels"`
	Comments []IssueComment `json:"comments"`
}

// IssueComment is one issue comment: its text, its author's login, and the
// author's repo association such as OWNER, MEMBER or NONE.
type IssueComment struct {
	Body        string `json:"body"`
	Author      string `json:"author"`
	Association string `json:"association"`
}

// Repo is the owner/repo the issue's URL names, or "" for another URL.
func (v IssueView) Repo() string {
	path, ok := strings.CutPrefix(v.URL, "https://github.com/")
	parts := strings.Split(path, "/")
	if !ok || len(parts) != 4 || parts[2] != "issues" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

// ViewIssue reads issue n of repo, an owner/repo slug, or of the working
// directory's repository when repo is empty. It uses one `gh issue view` and
// keeps stderr of gh out of the output.
func ViewIssue(ctx context.Context, repo, n string) (IssueView, error) {
	args := []string{"issue", "view", n}
	if repo != "" {
		args = append(args, "-R", repo)
	}
	args = append(args, "--json", "url,body,labels,comments",
		"--jq", "{url, body, labels: [.labels[].name], comments: [.comments[] | {body, author: .author.login, association: .authorAssociation}]}")
	cmd := exec.CommandContext(ctx, "gh", args...)
	out, err := cmd.Output()
	if err != nil {
		return IssueView{}, err
	}
	var v IssueView
	err = json.Unmarshal(out, &v)
	return v, err
}

// BotAuthors are the logins of issue n of repo's Bot comment authors, read
// as ViewIssue spells them. repo empty means the working directory's.
func BotAuthors(ctx context.Context, repo, n string) (map[string]bool, error) {
	out, err := exec.CommandContext(ctx, "gh", "api", "repos/"+cmp.Or(repo, "{owner}/{repo}")+"/issues/"+n+"/comments", "--paginate",
		"--jq", `.[] | select(.user.type == "Bot") | .user.login`).Output()
	if err != nil {
		return nil, err
	}
	bots := map[string]bool{}
	for _, login := range strings.Fields(string(out)) {
		bots[strings.ToLower(strings.TrimSuffix(login, "[bot]"))] = true
	}
	return bots, nil
}

// ViewerLogin is the login of the account gh is signed in as.
func ViewerLogin(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "gh", "api", "user", "--jq", ".login").Output()
	return strings.TrimSpace(string(out)), err
}

// readIssue reads issue n's body and labels. A 404 or 410, an issue deleted
// or never there, wraps ErrIssueGone.
func (g Client) readIssue(n int) (string, []string, error) {
	out, stderr, err := g.run("api", "--jq", "{body: (.body // \"\"), labels: [.labels[].name]}", "repos/"+g.repo+"/issues/"+strconv.Itoa(n))
	if err != nil && goneREST(stderr) {
		return "", nil, fmt.Errorf("%w: %w", ErrIssueGone, err)
	}
	if err != nil {
		return "", nil, err
	}
	var v struct {
		Body   string   `json:"body"`
		Labels []string `json:"labels"`
	}
	err = json.Unmarshal(out, &v)
	return v.Body, v.Labels, err
}

// PR reads pull request n's number, title, body and author as GitHub holds them now.
func (g Client) PR(n int) (Target, error) {
	out, err := g.api("--jq", "{number, title, body: (.body // \"\"), author: .user.login, created_at}", "pulls/"+strconv.Itoa(n))
	if err != nil {
		return Target{}, err
	}
	var t Target
	err = json.Unmarshal(out, &t)
	return t, err
}

// Public reports whether anyone can read repo, an owner/name. One GitHub says
// is not there may be private, so it is not public.
func (g Client) Public(repo string) (bool, error) {
	out, stderr, err := g.run("api", "--jq", ".private", "repos/"+repo)
	if err != nil && goneREST(stderr) {
		return false, nil
	}
	return strings.TrimSpace(string(out)) == "false", err
}

func (g Client) OpenPRs() ([]Target, error) {
	out, err := g.api("--paginate", "--jq", ".[] | {number, title, body: (.body // \"\"), author: .user.login, created_at}", "pulls?state=open&per_page=100")
	if err != nil {
		return nil, err
	}
	return decodeLines[Target](out)
}

// PRHead is an open pull request and the commit its branch ends on.
type PRHead struct {
	Number int    `json:"number"`
	SHA    string `json:"sha"`
}

// OpenHeads returns each open pull request with its head commit. A
// read-only client reads them once.
func (g Client) OpenHeads() ([]PRHead, error) {
	if g.heads == nil {
		return g.readHeads()
	}
	g.heads.once.Do(func() { g.heads.heads, g.heads.err = g.readHeads() })
	return g.heads.heads, g.heads.err
}

// PrefetchHeads reads the open pull requests' heads in the background when
// wanted says so, for a later OpenHeads to find. stop ends a read still
// running and forgets a failed one, so no gh outlives the caller.
func (g Client) PrefetchHeads(ctx context.Context, wanted func(context.Context) bool) (stop func()) {
	if g.heads == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	ahead := g
	ahead.ctx = ctx
	done := make(chan struct{})
	go func() {
		defer close(done)
		if wanted(ctx) {
			_, _ = ahead.OpenHeads()
		}
	}()
	return func() {
		cancel()
		<-done
		if g.heads.err != nil {
			*g.heads = headsResult{}
		}
	}
}

// readHeads reads each open pull request's head commit from GitHub.
func (g Client) readHeads() ([]PRHead, error) {
	out, err := g.api("--paginate", "--jq", ".[] | {number, sha: .head.sha}", "pulls?state=open&per_page=100")
	if err != nil {
		return nil, err
	}
	return decodeLines[PRHead](out)
}

// PRCommits returns the commits of pull request n.
func (g Client) PRCommits(n int) ([]string, error) {
	out, err := g.api("--paginate", "--jq", ".[].sha", "pulls/"+strconv.Itoa(n)+"/commits?per_page=100")
	return strings.Fields(string(out)), err
}

// DirFiles returns the files pull request n changes directly under dir,
// with each one's status and diff.
func (g Client) DirFiles(n int, dir string) ([]FileChange, error) {
	jq := fmt.Sprintf(`.[] | select(.filename | startswith(%q)) | {filename, status, patch: (.patch // "")}`, dir+"/")
	out, err := g.api("--paginate", "--jq", jq, "pulls/"+strconv.Itoa(n)+"/files?per_page=100")
	if err != nil {
		return nil, err
	}
	return decodeLines[FileChange](out)
}

// ReleasedFiles returns the newest GitHub release's tag and the files
// directly under dir at that tag. The tag is empty when the repo has no
// release, and the files are none when the tag has no such folder.
func (g Client) ReleasedFiles(dir string) (string, []string, error) {
	out, err := g.api("--jq", ".[0].tag_name // empty", "releases?per_page=1")
	tag := strings.TrimSpace(string(out))
	if err != nil || tag == "" {
		return "", nil, err
	}
	out, err = g.api("--jq", `.[] | select(.type == "dir") | .name`, "contents?ref="+tag)
	if err != nil || !slices.Contains(strings.Fields(string(out)), dir) {
		return tag, nil, err
	}
	out, err = g.api("--jq", `.[] | select(.type == "file") | .path`, "contents/"+dir+"?ref="+tag)
	return tag, strings.Fields(string(out)), err
}

// Repo is the owner/name the client reaches.
func (g Client) Repo() string {
	return g.repo
}

// OpenLabeled returns every open issue carrying label, with its labels.
func (g Client) OpenLabeled(label string) ([]Target, error) {
	jq := `.[] | select(.pull_request == null) | {number, title, body: (.body // ""), labelNames: [.labels[].name]}`
	out, err := g.api("--paginate", "--jq", jq, "issues?labels="+url.QueryEscape(label)+"&state=open&per_page=100")
	if err != nil {
		return nil, err
	}
	return decodeLines[Target](out)
}

// SubIssues returns issue n's sub-issues, each as owner/name#number, in the
// order GitHub lists them.
func (g Client) SubIssues(n int) ([]string, error) {
	jq := `.[] | {number, repo: (.repository_url | sub("^.*/repos/"; ""))}`
	out, err := g.api("--paginate", "--jq", jq, "issues/"+strconv.Itoa(n)+"/sub_issues?per_page=100")
	if err != nil {
		return nil, err
	}
	subs, err := decodeLines[struct {
		Number int    `json:"number"`
		Repo   string `json:"repo"`
	}](out)
	refs := make([]string, len(subs))
	for i, s := range subs {
		refs[i] = s.Repo + "#" + strconv.Itoa(s.Number)
	}
	return refs, err
}

// ParentOf reads the parent issue of the issue full, an owner/name#number, as
// owner/name#number, or "" when it has none. An issue that is gone or in a
// repository the token cannot read fails with ErrIssueGone.
func (g Client) ParentOf(full string) (string, error) {
	name, num, _ := strings.Cut(full, "#")
	if name == "" || num == "" {
		return "", fmt.Errorf("%q is not owner/name#number", full)
	}
	jq := `if .parent_issue_url then (.parent_issue_url | sub("^.*/repos/"; "") | sub("/issues/"; "#")) else "" end`
	out, stderr, err := g.run("api", "--jq", jq, "repos/"+name+"/issues/"+num)
	return strings.TrimSpace(string(out)), unreadable(err, stderr)
}

// ParentTarget reads issue n's parent issue in this repository as a target
// with its title, body and labels as GitHub holds them now. ok is false when
// n has no parent, or its parent is in another repository, which this
// repository's issue-check does not judge.
func (g Client) ParentTarget(n int) (t Target, ok bool, err error) {
	parent, err := g.ParentOf(g.repo + "#" + strconv.Itoa(n))
	if err != nil || parent == "" {
		return Target{}, false, err
	}
	name, num, _ := strings.Cut(parent, "#")
	if !strings.EqualFold(name, g.repo) {
		return Target{}, false, nil
	}
	out, stderr, err := g.run("api", "--jq", `{id, number, title, body: (.body // ""), labelNames: [.labels[].name]}`, "repos/"+g.repo+"/issues/"+num)
	if err != nil {
		return Target{}, false, unreadable(err, stderr)
	}
	err = json.Unmarshal(out, &t)
	return t, err == nil, err
}

// unreadable wraps err with ErrIssueGone when stderr says the issue is gone
// or forbidden.
func unreadable(err error, stderr string) error {
	if err != nil && (goneREST(stderr) || forbidden(stderr)) {
		return fmt.Errorf("%w: %w", ErrIssueGone, err)
	}
	return err
}

// forbidden is a 403 that is not a rate limit or abuse block.
func forbidden(stderr string) bool {
	low := strings.ToLower(stderr)
	return strings.Contains(low, "http 403") && !strings.Contains(low, "rate limit") && !strings.Contains(low, "abuse")
}

// verdictsQuery lists an issue's comments with the hidden state, which only
// GraphQL exposes.
const verdictsQuery = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) {
  repository(owner: $owner, name: $name) {
    issue(number: $number) {
      comments(first: 100, after: $endCursor) {
        pageInfo { hasNextPage endCursor }
        nodes { id databaseId body isMinimized author { login __typename } }
      }
    }
  }
}`

// Verdicts returns kind's issue-check verdict comments, oldest first, counting
// only the fitness bot's so pasted markers are never trusted.
func (g Client) Verdicts(n int, kind string) ([]Verdict, error) {
	owner, name, _ := strings.Cut(g.repo, "/")
	var tests []string
	for _, p := range MarkerPrefixes(kind) {
		tests = append(tests, fmt.Sprintf("contains(%q)", p))
	}
	jq := `.data.repository.issue.comments.nodes[]
		| select(.body | ` + strings.Join(tests, " or ") + `)
		| {id: .databaseId, nodeId: .id, body, isHidden: .isMinimized, author}`
	out, err := g.issueQuery("api", "graphql", "--paginate",
		"-f", "query="+verdictsQuery, "-F", "owner="+owner, "-F", "name="+name,
		"-F", "number="+strconv.Itoa(n), "--jq", jq)
	if err != nil {
		return nil, err
	}
	found, err := decodeLines[Verdict](out)
	return byBot(found, func(v Verdict) string { return v.Author.rest() }), err
}

// byBot keeps the items the fitness bot wrote.
func byBot[T any](items []T, writer func(T) string) []T {
	var kept []T
	for _, item := range items {
		if writer(item) == BotLogin() {
			kept = append(kept, item)
		}
	}
	return kept
}

// authoredBody is one comment's body and its REST author login.
type authoredBody struct {
	Body   string `json:"body"`
	Author string `json:"author"`
}

// CommentBodies returns the bodies of the comments the fitness bot wrote on
// issue n, so a marker another author pastes never counts. It selects
// objects, not bare bodies: gh prints a string result raw rather than as
// JSON, which would not decode.
func (g Client) CommentBodies(n int) ([]string, error) {
	out, err := g.api("--paginate", "--jq", ".[] | {body: (.body // \"\"), author: .user.login}", "issues/"+strconv.Itoa(n)+"/comments?per_page=100")
	if err != nil {
		return nil, err
	}
	all, err := decodeLines[authoredBody](out)
	comments := byBot(all, func(c authoredBody) string { return c.Author })
	bodies := make([]string, len(comments))
	for i, c := range comments {
		bodies[i] = c.Body
	}
	return bodies, err
}

// OpenIssueNumber is the number of the open issue titled title, or 0.
func (g Client) OpenIssueNumber(title string) (int, error) {
	out, err := g.api("--paginate", "--jq", ".[] | select(.pull_request == null) | {number, title}", "issues?state=open&per_page=100")
	if err != nil {
		return 0, err
	}
	issues, err := decodeLines[Target](out)
	for _, i := range issues {
		if i.Title == title {
			return i.Number, err
		}
	}
	return 0, err
}

// CreateIssue opens an issue and returns its number.
func (g Client) CreateIssue(title, body string) (int, error) {
	out, err := g.api("-X", "POST", "--jq", ".number", "-f", "title="+title, "-f", "body="+body, "issues")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

// PutFile commits a new file to branch through the contents API, which
// GitHub signs.
func (g Client) PutFile(branch, path, message, content string) error {
	enc := base64.StdEncoding.EncodeToString([]byte(content))
	_, err := g.api("-X", "PUT", "-f", "message="+message, "-f", "content="+enc, "-f", "branch="+branch, "contents/"+path)
	return err
}

// EditPR sets pull request n's title and body.
func (g Client) EditPR(n int, title, body string) error {
	_, err := g.api("-X", "PATCH", "-f", "title="+title, "-f", "body="+body, "pulls/"+strconv.Itoa(n))
	return err
}

func (g Client) Comment(n int, body string) error {
	_, err := g.api("-X", "POST", "-f", "body="+body, "issues/"+strconv.Itoa(n)+"/comments")
	return err
}

func (g Client) Reopen(n int) error {
	_, err := g.api("-X", "PATCH", "-f", "state=open", "issues/"+strconv.Itoa(n))
	return err
}

// closingPRQuery reads the latest closed event's closer, which only GraphQL
// exposes, and a merge commit is traced back to its PR.
const closingPRQuery = `query($owner: String!, $name: String!, $n: Int!) {
  repository(owner: $owner, name: $name) {
    issue(number: $n) {
      timelineItems(itemTypes: CLOSED_EVENT, last: 1) {
        nodes { ... on ClosedEvent { closer {
          ... on PullRequest { author { login } mergedBy { login } }
          ... on Commit { associatedPullRequests(first: 1) { nodes { author { login } mergedBy { login } } } }
        } } }
      }
    }
  }
}`

// closingPRFilter picks the PR from either closer shape, or nothing.
const closingPRFilter = `.data.repository.issue.timelineItems.nodes[0].closer as $c
  | ($c.associatedPullRequests.nodes[0] // $c // {})
  | {author: (.author.login // ""), merger: (.mergedBy.login // "")}`

func (g Client) ClosingPR(n int) (Closer, error) {
	owner, name, _ := strings.Cut(g.repo, "/")
	out, err := g.issueQuery("api", "graphql",
		"-f", "query="+closingPRQuery, "-F", "owner="+owner, "-F", "name="+name, "-F", "n="+strconv.Itoa(n),
		"--jq", closingPRFilter)
	if err != nil {
		return Closer{}, err
	}
	var c Closer
	err = json.Unmarshal(out, &c)
	return c, err
}

func (g Client) EditComment(id int64, body string) error {
	_, err := g.api("-X", "PATCH", "-f", "body="+body, "issues/comments/"+strconv.FormatInt(id, 10))
	return err
}

// HideComment collapses a comment as outdated.
func (g Client) HideComment(nodeID string) error {
	_, err := g.gh("api", "graphql", "--silent",
		"-f", "query=mutation($id: ID!) { minimizeComment(input: {subjectId: $id, classifier: OUTDATED}) { clientMutationId } }",
		"-f", "id="+nodeID)
	return err
}

// EnsureLabel creates the repo label when it is missing.
func (g Client) EnsureLabel(name, color string) error {
	if _, err := exec.Command("gh", "api", "--silent", "repos/"+g.repo+"/labels/"+name).Output(); err == nil {
		return nil
	}
	_, err := g.api("-X", "POST", "-f", "name="+name, "-f", "color="+color, "labels")
	return err
}

func (g Client) AddLabels(n int, names []string) error {
	args := []string{"-X", "POST", "--silent"}
	for _, l := range names {
		args = append(args, "-f", "labels[]="+l)
	}
	_, err := g.api(append(args, "issues/"+strconv.Itoa(n)+"/labels")...)
	return err
}

func (g Client) RemoveLabel(n int, name string) error {
	_, err := g.api("-X", "DELETE", "--silent", "issues/"+strconv.Itoa(n)+"/labels/"+name)
	return err
}

// FirstReleaseWith is when the repo first published a release whose notes hold
// text, as GitHub writes a time. It is empty when none does.
func (g Client) FirstReleaseWith(text string) (string, error) {
	jq := fmt.Sprintf(`.[] | select(.draft | not) | select((.body // "") | contains(%q)) | .published_at`, text)
	out, err := g.api("--paginate", "--jq", jq, "releases?per_page=100")
	times := strings.Fields(string(out))
	if err != nil || len(times) == 0 {
		return "", err
	}
	return slices.Min(times), nil
}
