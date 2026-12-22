package metadata

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// noteLead matches what opens a comment before its first sentence. That is
// people it mentions, or the agent's name before a colon, a dash or a period.
var noteLead = regexp.MustCompile(`^(?:@[\w-]+[,:]?\s+|(?:[\w'’]+ ){0,2}(?:claude|codex)(?: \([\w ]+\)| here)?(?::| \x{2014}|\.)\s+)*`)

// statusNote is one kind of status note, by how its first sentence opens.
type statusNote struct {
	kind  string
	opens *regexp.Regexp
}

// statusNotes are the notes a status page replaces. Each pattern matches only
// at the start, so a comment that mentions a state in passing never counts.
var statusNotes = []statusNote{
	{"ready", regexp.MustCompile(`^(?:(?:this|the|pr|is|now) )*ready (?:for|to) (?:(?:your|re-?|final) ?)?(?:approval|approve|review|merge)\b`)},
	{"claim", regexp.MustCompile(`^(?:(?:claude|codex|i)(?:['’]m| is| am)? )?(?:now )?(?:claiming|taking|picking up|working on|building|starting(?: on)?) (?:this|it)\b`)},
	{"progress", regexp.MustCompile(`^(?:(?:claude|codex|i) )?(?:just )?(?:(?:rebased|installed|pushed|force-pushed) |(?:status|progress): |green (?:again|after|now)\b|still (?:working|building)\b)`)},
}

// findingWord matches a word that reports something broken. The author must
// see that, so a claim or progress note with one is a finding.
var findingWord = regexp.MustCompile(`\b(?:fail(?:s|ed|ing|ure)?s?|broken?|breaks|breaking|bugs?|crash(?:es|ed|ing)?|wrong|red|blocked|errors?)\b`)

// noteKind is the kind of status note body is, or "" for any other comment.
func noteKind(body string) string {
	text := strings.ToLower(strings.Join(strings.Fields(body), " "))
	text = strings.TrimPrefix(text, noteLead.FindString(text))
	i := slices.IndexFunc(statusNotes, func(n statusNote) bool { return n.opens.MatchString(text) })
	if i < 0 || statusNotes[i].kind != "ready" && findingWord.MatchString(text) {
		return ""
	}
	return statusNotes[i].kind
}

// agentAccount is the one login the agents write as. Every other bot is an
// app that keeps no status page.
const agentAccount = "json-claude-bot"

// statusComment reports whether t is the comment `fitness status publish`
// keeps. Anyone can paste its marker, so it counts from the agents alone.
func statusComment(t target) bool {
	c := *t.Comment
	return strings.Contains(c.URL, "/pull/") && c.Author == agentAccount && strings.HasSuffix(strings.TrimSpace(t.Body), prartifact.Marker(statusPage))
}

// commentLinks judges what the text checks cannot see. It fails a status note
// an agent left on a PR, unless the note answers a person.
func commentLinks(t target, gh aftereffect.Client, _ blobChecker) []string {
	kind := strayNote(t)
	if kind == "" {
		return nil
	}
	answer, err := answersPerson(t, gh)
	if err != nil {
		return []string{readFailure(fmt.Sprintf("cannot read the comments before this %s note: %v", kind, err), err)}
	}
	if answer {
		return nil
	}
	pr := prartifact.PR{Repo: gh.Repo(), Number: t.Number}
	return []string{fmt.Sprintf("a %s note belongs in the PR's status, not in a comment of its own; %s, which updates %s and the one status comment, then delete this comment", kind, publishFix(pr), pr.TabURL())}
}

// publishFix tells an agent how to update pr's status page.
func publishFix(pr prartifact.PR) string {
	return "run fitness status publish " + pr.URL() + " --body-file status.md"
}

// strayNote is the kind of status note t is, when an agent left it on a PR's
// conversation, else "". A review comment is never one.
func strayNote(t target) string {
	c := *t.Comment
	if c.Review || !strings.Contains(c.URL, "/pull/") || c.Author != agentAccount {
		return ""
	}
	return noteKind(t.Body)
}

// answersPerson reports whether what came last before t is a person's, among
// the PR's comments and reviews.
func answersPerson(t target, gh aftereffect.Client) (bool, error) {
	thread, err := gh.ThreadComments(t.Number, false, time.Unix(0, 0))
	if err != nil {
		return false, err
	}
	reviews, err := gh.Reviews(t.Number)
	before := slices.DeleteFunc(append(thread, reviews...), func(o target) bool { return !precedes(o, t) })
	if err != nil || len(before) == 0 {
		return false, err
	}
	last := slices.MaxFunc(before, func(a, b target) int { return cmp.Compare(a.Comment.CreatedAt, b.Comment.CreatedAt) })
	return last.Comment.Author != agentAccount, nil
}

// precedes reports whether o was said before t, leaving out what may stand
// between a question and its answer.
func precedes(o, t target) bool { return o.Comment.CreatedAt < t.Comment.CreatedAt && !aside(o) }

// aside reports whether o is by an app, or is the agent's own review or status
// comment.
func aside(o target) bool {
	c := *o.Comment
	app := strings.HasSuffix(c.Author, "[bot]") || c.Author == aftereffect.BotLogin()
	return app || c.Review && c.Author == agentAccount || statusComment(o)
}
