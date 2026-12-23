package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/metadata"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// talkLimit ends every GitHub read one comment waits for.
const talkLimit = 5 * time.Second

// prTalk is a call that adds a comment to the conversation of a PR, or of
// what may be one.
type prTalk struct {
	// dir and repo are the post's own.
	dir, repo string
	// ref is what the call names: a number, a URL, a branch, or nothing for
	// the folder's own PR. Its known is false when the shell builds it.
	ref shellWord
	// pull says the call takes only a PR, and node that ref is a GraphQL ID.
	pull, node bool
	account    ghAccount
	// repeat says an earlier call of the command joins the same conversation.
	repeat bool
}

// joins reports whether t and other name one conversation the same way, or
// by its number and by its URL.
func (t *prTalk) joins(other prTalk) bool {
	return t.key() == other.key()
}

// key names the conversation as far as the command alone tells.
func (t *prTalk) key() string {
	name := t.ref.text
	if n, _ := t.named(); n != 0 {
		name = strconv.Itoa(n)
	}
	return cmp.Or(refRepo(t.ref), t.repo, originOf(t.dir)) + " " + name
}

// at places the talk in post's folder and repo, as account posts it.
func (t *prTalk) at(post ghPost, account ghAccount) *prTalk {
	if t != nil {
		t.dir, t.repo, t.account = post.dir, post.repo, account
	}
	return t
}

// ghAccount is how a command picks the account gh posts as. It holds the
// variables set, and whether the shell builds one or switches the login.
type ghAccount struct {
	env    []string
	hidden bool
}

// setsAccount matches the assignment of a variable gh picks its account from.
var setsAccount = regexp.MustCompile(`^(?:GH_TOKEN|GITHUB_TOKEN|GH_CONFIG_DIR|GH_HOST)=`)

// hidesAccount matches a word that drops such a variable. It also matches one
// that runs the command as another user or with none of the shell's variables.
var hidesAccount = regexp.MustCompile(`^(?:(?:-u|--unset=)?(?:GH_TOKEN|GITHUB_TOKEN|GH_CONFIG_DIR|GH_HOST)|sudo|-i|--ignore-environment)$`)

// with is the account after words set, drop or hide it.
func (a ghAccount) with(words []shellWord) ghAccount {
	for _, word := range words {
		a = a.reading(word)
	}
	return a
}

// reading is the account after one word. An assignment the shell builds
// hides it.
func (a ghAccount) reading(word shellWord) ghAccount {
	sets := setsAccount.MatchString(word.text)
	if sets && word.known {
		return ghAccount{env: append(slices.Clone(a.env), word.text), hidden: a.hidden}
	}
	a.hidden = a.hidden || sets || hidesAccount.MatchString(word.text)
	return a
}

// across is the account of a call, and of the calls after it. The words
// before the command count for that call alone, unless no command follows.
func (a ghAccount) across(before, command []shellWord) (own, after ghAccount) {
	own = a.with(before)
	if len(command) == 0 {
		return own, own
	}
	switch filepath.Base(command[0].text) {
	case "export", "unset":
		return own, a.with(command)
	case "gh":
		a.hidden = a.hidden || switchesLogin(command)
	}
	return own, a
}

// switchesLogin reports whether a gh call changes the account gh is logged
// in as.
func switchesLogin(words []shellWord) bool {
	return len(words) > 2 && words[1].text == "auth" && slices.Contains([]string{"switch", "login", "logout"}, words[2].text)
}

// talkValueFlags are the flags of the gh comment and close commands that read
// the next word as their value.
var talkValueFlags = []string{"-R", "--repo", "-b", "--body", "-F", "--body-file", "-c", "--comment", "-r", "--reason", "--duplicate-of", "--attach"}

// commandTalk is the conversation a gh command joins, or nil for one that
// posts elsewhere or edits a comment already there.
func commandTalk(name string, words []shellWord) *prTalk {
	noun, verb, _ := strings.Cut(name, " ")
	if verb != "comment" && verb != "close" || hasWord(words, "--edit-last") && !hasWord(words, "--create-if-none") {
		return nil
	}
	return &prTalk{ref: operand(words), pull: noun == "pr"}
}

// hasWord reports whether one of words is text.
func hasWord(words []shellWord, text string) bool {
	return slices.ContainsFunc(words, func(w shellWord) bool { return w.text == text })
}

// redirection matches a word that sends output to a file, and bareRedirection
// one whose file is the next word.
var (
	redirection     = regexp.MustCompile(`^\d*>`)
	bareRedirection = regexp.MustCompile(`^\d*>>?$`)
)

// operand is the first of words that names what the call acts on, or an
// empty word.
func operand(words []shellWord) shellWord {
	for i := 0; i < len(words); {
		width := asideWidth(words[i].text)
		if width == 0 {
			return words[i]
		}
		i += width
	}
	return shellWord{known: true}
}

// asideWidth is how many words a flag or a redirection takes with its value,
// or 0 for any other word.
func asideWidth(word string) int {
	switch {
	case slices.Contains(talkValueFlags, word) || bareRedirection.MatchString(word):
		return 2
	case strings.HasPrefix(word, "-") || redirection.MatchString(word):
		return 1
	}
	return 0
}

// issueComments matches the REST path that adds a comment to an issue or a
// PR, capturing its number.
var issueComments = regexp.MustCompile(`^/?repos/[^/]+/[^/]+/issues/([^/]*)/comments$`)

// mutationSubject matches the subject of an addComment mutation, written in
// the query or given as a variable.
var mutationSubject = regexp.MustCompile(`\baddComment\s*\(\s*input\s*:\s*\{[^}]*\bsubjectId\s*:\s*(?:"([^"]+)"|\$(\w+))`)

// talk is the conversation an api call joins, or nil for another call.
func (api apiCall) talk() *prTalk {
	if m := issueComments.FindStringSubmatch(api.endpoint); m != nil {
		_, err := strconv.Atoi(m[1])
		return &prTalk{ref: shellWord{text: m[1], known: err == nil}}
	}
	if api.endpoint != "graphql" {
		return nil
	}
	query, vars, _ := api.graphQLRequest()
	m := mutationSubject.FindStringSubmatch(query)
	if m == nil {
		return nil
	}
	ref := shellWord{text: m[1], known: true}
	if m[2] != "" {
		ref.text, ref.known = vars(m[2])
	}
	return &prTalk{ref: ref, node: true}
}

// judge blocks the comment when its repo names an agent account and the
// comment answers no person or gh posts as someone else. A read that fails
// lets it through with a warning.
func (t prTalk) judge() hookResult {
	ctx, cancel := context.WithTimeout(context.Background(), talkLimit)
	defer cancel()
	result, err := t.judgeWithin(ctx)
	if err != nil {
		return hookResult{ran: true, warning: fmt.Sprintf("fitness: can't tell whether this comment answers a person on a PR (%v), so this comment posts unchecked. "+
			"An agent comments on a PR only to answer a person.", err)}
	}
	return result
}

// judgeWithin is judge until ctx ends, with the read that failed as its error.
func (t prTalk) judgeWithin(ctx context.Context) (hookResult, error) {
	t, err := t.located(ctx)
	if err != nil || t.repo == "" {
		return hookResult{}, err
	}
	gh := aftereffect.ReadOnlyClient(ctx, t.repo)
	account, err := t.agentAccount(ctx, gh)
	if err != nil || account == "" {
		return hookResult{}, err
	}
	return t.judgeAs(ctx, gh, account)
}

// located is t with the repo it posts to, and for a GraphQL subject the PR's
// number. The repo is "" when the subject is no PR.
func (t prTalk) located(ctx context.Context) (prTalk, error) {
	if !t.node {
		t.repo = cmp.Or(refRepo(t.ref), t.repo, originOf(t.dir))
		if t.repo == unknownRepo {
			return t, errors.New("the shell builds its repo")
		}
		return t, nil
	}
	if !t.ref.known {
		return t, errors.New("the shell builds its subject")
	}
	repo, number, err := aftereffect.PullNode(ctx, t.ref.text)
	t.repo, t.pull, t.ref.text = repo, true, strconv.Itoa(number)
	return t, err
}

// originOf is the GitHub repo of the checkout holding dir, or "".
func originOf(dir string) string {
	root, err := gitx.Repo(dir).Toplevel()
	if err != nil {
		return ""
	}
	return gitx.OriginSlug(root)
}

// agentAccount is the account agents write as in t's repo, or "" with the
// rule off. A repo with no checkout here has its config read from GitHub.
func (t prTalk) agentAccount(ctx context.Context, gh aftereffect.Client) (string, error) {
	if root, ok := fitnessRoot(t.dir); ok && gitx.OriginSlug(root) == t.repo {
		cfg, err := conf.Load(root)
		if account := cfg.AgentAccountOf(); err != nil || account != "" {
			return account, err
		}
		return policyAccount(ctx, t.repo)
	}
	return remoteAccount(ctx, gh)
}

// remoteAccount is the agent account the config on GitHub names, else the
// one its org's policy does.
func remoteAccount(ctx context.Context, gh aftereffect.Client) (string, error) {
	text, err := gh.FileText(conf.FileName)
	if err != nil {
		return "", err
	}
	var cfg conf.Config
	if err := json.Unmarshal([]byte(cmp.Or(text, "{}")), &cfg); err != nil || cfg.AgentAccount != "" {
		return cfg.AgentAccount, err
	}
	return policyAccount(ctx, gh.Repo())
}

// policyAccount is the agent account the policy of repo's org names, or "". It
// reads as the account gh is logged in to, which may see a private .github repo.
func policyAccount(ctx context.Context, repo string) (string, error) {
	org, _, _ := strings.Cut(repo, "/")
	text, err := aftereffect.ReadOnlyClient(ctx, org+"/.github").FileText(conf.PolicyFile)
	if err != nil || text == "" {
		return "", err
	}
	policy, err := conf.ParsePolicy(org, []byte(text))
	if err != nil {
		return "", err
	}
	return policy.AgentAccount, nil
}

// judgeAs judges the comment as one from account. It reads the login
// beside the conversation, so the call waits only for the slower one.
func (t prTalk) judgeAs(ctx context.Context, gh aftereffect.Client, account string) (hookResult, error) {
	if t.pull && !t.ref.known {
		return blocked("can't tell which PR this comment goes to, since the shell builds its name; write its number in the command"), nil
	}
	reads := []func() (string, error){
		func() (string, error) { return t.noAnswer(ctx, gh, account) },
		func() (string, error) { return t.wrongLogin(ctx, account) },
	}
	errs := make([]error, len(reads))
	reasons := par.Map(len(reads), len(reads), func(i int) (reason string) {
		reason, errs[i] = reads[i]()
		return reason
	})
	return t.settled(reasons, errs)
}

// settled is the result of the two reads. An issue takes any comment, and so
// does what may be one.
func (t prTalk) settled(reasons []string, errs []error) (hookResult, error) {
	if reasons[0] == notPull || errs[0] != nil && !t.pull {
		return hookResult{}, errs[0]
	}
	if reason := joined(reasons); reason != "" {
		return blocked(reason), nil
	}
	return hookResult{}, errors.Join(errs...)
}

// notPull is noAnswer's word for an issue, whose comments anyone may write.
const notPull = "issue"

// noAnswer says why the comment answers no person. It is "" when it answers
// one, and notPull on an issue.
func (t prTalk) noAnswer(ctx context.Context, gh aftereffect.Client, account string) (string, error) {
	n, err := t.number(ctx, gh)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return notPull, nil
	}
	return t.unasked(gh, n, account)
}

// unasked says why a comment on PR n answers no person, or "".
func (t prTalk) unasked(gh aftereffect.Client, n int, account string) (string, error) {
	if t.repeat {
		return "this command comments on the PR more than once, and an agent gives a person one answer; send one comment", nil
	}
	answers, err := metadata.AnswersPerson(gh, n, "", account)
	if err != nil || answers {
		return "", err
	}
	return fmt.Sprintf("no person commented or reviewed last on https://github.com/%s/pull/%d, and an agent comments on a PR only to answer a person; %s. "+
		"After one answer, wait for a person to write again", t.repo, n, metadata.AnswerElsewhere), nil
}

// wrongLogin says that gh posts as another account than the agents', or "".
func (t prTalk) wrongLogin(ctx context.Context, account string) (string, error) {
	if t.account.hidden {
		return "", errors.New("the command picks its own gh account")
	}
	login, err := aftereffect.Login(ctx, t.account.env)
	if err != nil || strings.EqualFold(login, account) {
		return "", err
	}
	return fmt.Sprintf("gh posts as %s, not as %s, the agentAccount this repo's agents write as; post as %s", login, account, account), nil
}

// refURL matches the URL of a PR or an issue, capturing its repo, its kind
// and its number.
var refURL = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/(pull|issues)/(\d+)`)

// refRepo is the repo a URL names, or "" for any other word.
func refRepo(ref shellWord) string {
	if m := refURL.FindStringSubmatch(ref.text); m != nil && ref.known {
		return strings.ToLower(m[1])
	}
	return ""
}

// number is the PR's number, or 0 for an issue.
func (t prTalk) number(ctx context.Context, gh aftereffect.Client) (int, error) {
	if !t.ref.known {
		return 0, errors.New("the shell builds its number")
	}
	n, pull := t.named()
	switch {
	case n == 0:
		return t.picked(ctx)
	case pull:
		return n, nil
	}
	pull, err := gh.IsPull(n)
	if !pull {
		return 0, err
	}
	return n, err
}

// named is the number the call names, or 0 for a branch or nothing, and
// whether the call shows it is a PR's.
func (t prTalk) named() (n int, pull bool) {
	text, pull := strings.TrimPrefix(t.ref.text, "#"), t.pull
	if m := refURL.FindStringSubmatch(t.ref.text); m != nil {
		text, pull = m[3], pull || m[2] == "pull"
	}
	n, _ = strconv.Atoi(text)
	return n, pull
}

// picked is the number of the PR gh picks for a branch, or for the folder.
func (t prTalk) picked(ctx context.Context) (int, error) {
	var args []string
	if t.ref.text != "" {
		args = []string{t.ref.text, "-R", t.repo}
	}
	return aftereffect.PullNumber(ctx, t.dir, args...)
}

// blocked is the result that refuses a comment for reason.
func blocked(reason string) hookResult {
	return hookResult{reason: "fitness: " + reason + ".", failed: 1, lines: 1, checks: []string{"comment-check"}, ran: true}
}
