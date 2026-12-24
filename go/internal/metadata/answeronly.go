package metadata

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// AnswerElsewhere tells an agent where to write what answers no person.
const AnswerElsewhere = "answer on the review thread, or put lasting facts in the PR body"

// commentLinks judges what the text checks cannot see. It fails a comment the
// agent account left on a PR, unless the comment answers a person.
func commentLinks(t target, gh aftereffect.Client, b blobChecker) []string {
	if !onPull(*t.Comment) {
		return nil
	}
	cfg, err := conf.Load(b.root)
	if err != nil {
		return []string{"cannot read which account agents comment as: " + err.Error()}
	}
	if account := cfg.AgentAccountOf(); account != "" && strings.EqualFold(t.Comment.Author, account) {
		return unasked(t, gh, account)
	}
	return nil
}

// unasked is the finding for account's comment t on a PR when it answers no
// person.
func unasked(t target, gh aftereffect.Client, account string) []string {
	answers, err := AnswersPerson(gh, t.Number, t.Comment.CreatedAt, account)
	switch {
	case err != nil:
		return []string{readFailure("cannot read who spoke before this comment: "+err.Error(), err)}
	case answers:
		return nil
	}
	return []string{"an agent comments on a PR only to answer a person, and no person commented or reviewed last; delete this comment, then " + AnswerElsewhere}
}

// AnswersPerson reports whether a person spoke last on PR n before the time
// before, or by now for "". Everyone but account and the apps is a person.
func AnswersPerson(gh aftereffect.Client, n int, before, account string) (bool, error) {
	thread, err := gh.ThreadComments(n, false, time.Unix(0, 0))
	if err != nil {
		return false, err
	}
	reviews, err := gh.Reviews(n)
	if err != nil {
		return false, err
	}
	spoken := slices.DeleteFunc(append(thread, reviews...), func(o target) bool {
		return before != "" && o.Comment.CreatedAt >= before || aside(*o.Comment, account)
	})
	if len(spoken) == 0 {
		return false, nil
	}
	last := slices.MaxFunc(spoken, func(a, b target) int { return cmp.Compare(a.Comment.CreatedAt, b.Comment.CreatedAt) })
	return !strings.EqualFold(last.Comment.Author, account), nil
}

// onPull reports whether c is on a PR's conversation, which a review comment
// is not.
func onPull(c aftereffect.Comment) bool {
	return !c.Review && strings.Contains(c.URL, "/pull/")
}

// aside reports whether c may stand between a question and its answer. That
// is a comment by an app, or the agent's own review.
func aside(c aftereffect.Comment, account string) bool {
	app := strings.HasSuffix(c.Author, "[bot]") || c.Author == aftereffect.BotLogin()
	return app || c.Review && strings.EqualFold(c.Author, account)
}
