package metadata

import (
	"fmt"
	"strings"
)

// trigger names in words what started the run that judges target n, such
// as "description edited", for its verdict's last-run line. An issue judged
// for another, such as a parent its sub-issue closing rejudges, names that
// issue.
func (ev ghEvent) trigger(n int) string {
	what := ev.action()
	if ev.Issue != nil && ev.Issue.Number != n && ev.Comment == nil {
		return fmt.Sprintf("#%d %s", ev.Issue.Number, what)
	}
	return what
}

// action is what the event did, in words.
func (ev ghEvent) action() string {
	switch {
	case ev.name == "workflow_dispatch":
		return "run by hand"
	case ev.Comment != nil:
		return "comment " + commentVerbs.of(ev.Action)
	case ev.name == "pull_request_review":
		return "review " + ev.Action
	case ev.Action == "edited":
		return ev.edited()
	}
	return actionWords.of(ev.Action)
}

// edited names the fields an edit changed.
func (ev ghEvent) edited() string {
	var fields []string
	if ev.Changes.Body != nil {
		fields = append(fields, "description")
	}
	if ev.Changes.Title != nil {
		fields = append(fields, "title")
	}
	if len(fields) == 0 {
		return "edited"
	}
	return strings.Join(fields, " and ") + " edited"
}

// words maps an event action to the words a verdict says, keeping any other
// action as it is with spaces for underscores.
type words map[string]string

func (w words) of(action string) string {
	if said, ok := w[action]; ok {
		return said
	}
	return strings.ReplaceAll(action, "_", " ")
}

// actionWords are the issue and PR actions whose words differ from GitHub's.
var actionWords = words{"synchronize": "commits pushed", "ready_for_review": "marked ready for review"}

// commentVerbs are the comment actions whose words differ from GitHub's.
var commentVerbs = words{"created": "posted"}
