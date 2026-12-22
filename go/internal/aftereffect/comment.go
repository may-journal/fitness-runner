package aftereffect

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// Comment is one issue or pull request review comment that comment-check
// judges.
type Comment struct {
	ID     int64
	Author string
	URL    string
	// Review marks a pull request review comment, whose replies go in its
	// thread; Root is that thread's first comment.
	Review bool
	Root   int64
	// CreatedAt is when it was posted, as GitHub writes a time.
	CreatedAt string
}

// kind is the REST segment the comment lives under: issues or pulls.
func (c Comment) kind() string {
	if c.Review {
		return "pulls"
	}
	return "issues"
}

// path is the REST path of the comment, or of one under it.
func (c Comment) path(rest ...string) string {
	return strings.Join(append([]string{c.kind(), "comments", strconv.FormatInt(c.ID, 10)}, rest...), "/")
}

// noticePrefix starts the marker that ties a reply to the comment it judges.
const noticePrefix = checkkit.MarkerPrefix + "comment-check:"

// Notice is one comment-check reply already on GitHub.
type Notice struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

// BotLogin is the account fitness posts as, and only its verdicts, notes and
// replies count, so a pasted marker never does. FITNESS_BOT_LOGIN overrides
// the Actions token's login.
func BotLogin() string {
	if login := os.Getenv("FITNESS_BOT_LOGIN"); login != "" {
		return login
	}
	return "github-actions[bot]"
}

// CommentReply keeps one reply, stating its last run, per failing comment,
// naming its author and violations, with a thumbs-down reaction. When the
// comment is fixed, the reply becomes a passing note and the reaction goes; a
// comment that always passed gets nothing.
func CommentReply(gh Client, t Target, errs []string) error {
	prior, err := gh.notice(t.Number, *t.Comment)
	if err != nil {
		return err
	}
	if len(errs) == 0 {
		return passed(gh, t, prior)
	}
	if NoneRan(errs) {
		return notJudged(gh, t, prior, errs)
	}
	return failed(gh, t, prior, errs)
}

// notJudged writes or refreshes a reply saying the checks could not run and
// why. It blames nothing, so it takes back an earlier thumbs-down.
func notJudged(gh Client, t Target, prior *Notice, errs []string) error {
	c := *t.Comment
	mark := noticeMarker(c.ID, "not run\n"+strings.Join(errs, "\n"))
	same := prior != nil && strings.Contains(prior.Body, mark)
	if err := gh.refreshNotice(t, prior, same, notRunNotice(c, errs, t.Run, mark)); err != nil || prior == nil || same {
		return err
	}
	return gh.dropReaction(c)
}

// notRunNotice names the checks that could not run and why, and promises
// the next run with results replaces it.
func notRunNotice(c Comment, errs []string, run *LastRun, mark string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "⚠️ The comment checks could not run, so they did not judge [this comment](%s). Nothing found it breaking a rule.\n\n", c.URL)
	b.WriteString(BulletList(notRunList(errs)))
	b.WriteString("\nRerun the failed job once that is fixed; the next run with results replaces this reply.")
	return b.String() + footer(run, mark)
}

// failed writes or refreshes the reply, then reacts.
func failed(gh Client, t Target, prior *Notice, errs []string) error {
	c := *t.Comment
	mark := noticeMarker(c.ID, strings.Join(errs, "\n"))
	same := prior != nil && strings.Contains(prior.Body, mark)
	if err := gh.refreshNotice(t, prior, same, failNotice(c, errs, t.Run, mark)); err != nil {
		return err
	}
	_, err := gh.api("-X", "POST", "--silent", "-f", "content=-1", c.path("reactions"))
	return err
}

// passed turns an earlier failing reply into a passing note and removes the
// reaction.
func passed(gh Client, t Target, prior *Notice) error {
	if prior == nil {
		return nil
	}
	c := *t.Comment
	if err := gh.writeNotice(0, c, prior, passNotice(c, t.Run, noticeMarker(c.ID, "pass"))); err != nil {
		return err
	}
	return gh.dropReaction(c)
}

// refreshNotice writes body over prior, unless prior already says the same
// verdict and the run is a sweep.
func (g Client) refreshNotice(t Target, prior *Notice, same bool, body string) error {
	if same && !t.Run.refreshes() {
		return nil
	}
	return g.writeNotice(t.Number, *t.Comment, prior, body)
}

// writeNotice edits prior to body, or posts body as a new reply, unless
// prior already says body, last run and all.
func (g Client) writeNotice(n int, c Comment, prior *Notice, body string) error {
	switch {
	case prior != nil && prior.Body == body:
		return nil
	case prior != nil:
		_, err := g.api("-X", "PATCH", "-f", "body="+body, noticePath(c, prior.ID))
		return err
	case c.Review:
		_, err := g.api("-X", "POST", "-f", "body="+body, fmt.Sprintf("pulls/%d/comments/%d/replies", n, c.Root))
		return err
	}
	return g.Comment(n, body)
}

// noticePath is the REST path of reply id, which lives where c does.
func noticePath(c Comment, id int64) string {
	return Comment{ID: id, Review: c.Review}.path()
}

// noticeMarker ties a reply to comment id and the verdict it states.
func noticeMarker(id int64, verdict string) string {
	return noticePrefix + strconv.FormatInt(id, 10) + ":" + shortHash(verdict) + " -->"
}

// failNotice lists the violations and mentions the author.
func failNotice(c Comment, errs []string, run *LastRun, mark string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "❌ %s [This comment](%s) breaks the comment rules:\n\n", mentions(c.Author), c.URL)
	b.WriteString(BulletList(errs))
	b.WriteString("\n" + RecheckHint + " Then edit the comment; this reply follows the edit.")
	return b.String() + footer(run, mark)
}

// RecheckHint tells an author how to judge a draft before posting it.
const RecheckHint = "Re-check a draft before posting with `fitness comment-check --blob -`, piping it in, or `fitness comment-check --blob \"<text>\"`."

// passNotice replaces a failing reply once the comment is fixed; its last
// run says when.
func passNotice(c Comment, run *LastRun, mark string) string {
	return fmt.Sprintf("%s [This comment](%s) now passes the comment rules.", passIcon, c.URL) + footer(run, mark)
}

// notice is the bot's reply already judging c, or nil.
func (g Client) notice(n int, c Comment) (*Notice, error) {
	return g.markedComment(c.kind(), n, noticePrefix+strconv.FormatInt(c.ID, 10)+":")
}

// markedComment returns the bot's first comment on issue or PR n, under kind,
// whose body holds prefix, or nil.
func (g Client) markedComment(kind string, n int, prefix string) (*Notice, error) {
	jq := fmt.Sprintf(`.[] | select(.user.login == %q and (.body // "" | contains(%q))) | {id, body}`, BotLogin(), prefix)
	out, err := g.api("--paginate", "--jq", jq, fmt.Sprintf("%s/%d/comments?per_page=100", kind, n))
	if err != nil {
		return nil, err
	}
	found, err := decodeLines[Notice](out)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// dropReaction removes the bot's thumbs-down from c.
func (g Client) dropReaction(c Comment) error {
	jq := fmt.Sprintf(`.[] | select(.user.login == %q) | .id`, BotLogin())
	out, err := g.api("--paginate", "--jq", jq, c.path("reactions")+"?content=-1&per_page=100")
	if err != nil {
		return err
	}
	for _, id := range strings.Fields(string(out)) {
		if _, err := g.api("-X", "DELETE", "--silent", c.path("reactions", id)); err != nil {
			return err
		}
	}
	return nil
}

// sweptComment is a comment as the repository-wide comment lists return it.
type sweptComment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	URL       string `json:"url"`
	Author    string `json:"author"`
	Parent    string `json:"parent"`
	InReplyTo int64  `json:"in_reply_to_id"`
	CreatedAt string `json:"created_at"`
}

// sweepJQ shapes each listed comment as a sweptComment.
const sweepJQ = `.[] | {id, body: (.body // ""), url: .html_url, author: .user.login,
	parent: (.issue_url // .pull_request_url), in_reply_to_id: (.in_reply_to_id // 0), created_at}`

// RecentComments lists the issue and review comments created or edited in
// the last days days, oldest first within each kind.
func (g Client) RecentComments(days int) ([]Target, error) {
	since := time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)
	var all []Target
	for _, kind := range []string{"issues", "pulls"} {
		out, err := g.api("--paginate", "--jq", sweepJQ, kind+"/comments?per_page=100&since="+since)
		if err != nil {
			return nil, err
		}
		found, err := decodeLines[sweptComment](out)
		if err != nil {
			return nil, err
		}
		all = append(all, sweptTargets(found, kind == "pulls")...)
	}
	return all, nil
}

// ThreadComments lists the comments on issue or PR n changed since since. A
// PR's review comments count too.
func (g Client) ThreadComments(n int, pull bool, since time.Time) ([]Target, error) {
	lists := []string{"issues/%d/comments"}
	if pull {
		lists = append(lists, "pulls/%d/comments")
	}
	return g.comments(n, "&since="+since.UTC().Format(time.RFC3339), lists...)
}

// PRComments lists everything people wrote on pull request n below its body:
// comments, review comments and reviews.
func (g Client) PRComments(n int) ([]Target, error) {
	return g.comments(n, "", "issues/%d/comments", "pulls/%d/comments", "pulls/%d/reviews")
}

// comments reads each list of what people wrote on issue or PR n, side by
// side, and keeps their order. query narrows them all.
func (g Client) comments(n int, query string, lists ...string) ([]Target, error) {
	read, err := par.MapErr(context.Background(), len(lists), len(lists), func(_ context.Context, i int) ([]Target, error) {
		out, err := g.api("--paginate", "--jq", sweepJQ, fmt.Sprintf(lists[i], n)+"?per_page=100"+query)
		if err != nil {
			return nil, err
		}
		found, err := decodeLines[sweptComment](out)
		return sweptTargets(found, strings.HasPrefix(lists[i], "pulls/")), err
	})
	return slices.Concat(read...), err
}

// listedRun is a run of a workflow as its runs list shows it.
type listedRun struct {
	ID         int64     `json:"id"`
	Title      string    `json:"display_title"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion"`
	Created    time.Time `json:"created_at"`
}

// judged reports a run that ended by judging, passing or failing.
func (r listedRun) judged() bool {
	return slices.Contains([]string{"success", "failure"}, r.Conclusion)
}

// missed reports a run that may never judge its comment: cancelled, or still
// running while a newer run of its group cancels it.
func (r listedRun) missed() bool {
	return r.Conclusion == "cancelled" || r.Status != "completed"
}

// of reports a run named name other than run runID.
func (r listedRun) of(name, runID string) bool {
	return r.Title == name && strconv.FormatInt(r.ID, 10) != runID
}

// BurstStart is when a burst on one issue or PR began, among the runs named
// name of run runID's workflow. It is zero when no run missed.
func (g Client) BurstStart(runID, name string) (time.Time, error) {
	workflow, err := g.api("--jq", ".workflow_id", "actions/runs/"+runID)
	if err != nil {
		return time.Time{}, err
	}
	jq := ".workflow_runs[] | {id, display_title, status, conclusion, created_at}"
	out, err := g.api("--jq", jq, "actions/workflows/"+strings.TrimSpace(string(workflow))+"/runs?per_page=100")
	if err != nil {
		return time.Time{}, err
	}
	runs, err := decodeLines[listedRun](out)
	return burstStart(runs, runID, name), err
}

// burstStart reads runs newest first, leaving out run runID. Once a run
// missed, the window starts at the newest judging run, or else the oldest run that missed.
func burstStart(runs []listedRun, runID, name string) time.Time {
	var start time.Time
	for _, r := range runs {
		if !r.of(name, runID) {
			continue
		}
		if r.judged() {
			return startAt(start, r.Created)
		}
		if r.missed() {
			start = r.Created
		}
	}
	return start
}

// startAt is judged when a run missed, so start is set, and zero otherwise.
func startAt(start, judged time.Time) time.Time {
	if start.IsZero() {
		return start
	}
	return judged
}

// ReviewComments lists the inline comments of review id on pull request n,
// so one run judges a whole submitted review.
func (g Client) ReviewComments(n int, id int64) ([]Target, error) {
	path := "pulls/" + strconv.Itoa(n) + "/reviews/" + strconv.FormatInt(id, 10) + "/comments?per_page=100"
	out, err := g.api("--paginate", "--jq", sweepJQ, path)
	if err != nil {
		return nil, err
	}
	found, err := decodeLines[sweptComment](out)
	if err != nil {
		return nil, err
	}
	return sweptTargets(found, true), nil
}

// reviewsJQ shapes each review that says something as a sweptComment. A review
// that only holds inline comments has no text of its own.
const reviewsJQ = `.[] | select(.state != "PENDING" and ((.body // "") != "" or .state != "APPROVED")) | {id, body: (.body // ""), url: .html_url,
	author: .user.login, parent: .pull_request_url, created_at: .submitted_at}`

// Reviews lists the reviews of pull request n, without each approval that has
// no words.
func (g Client) Reviews(n int) ([]Target, error) {
	out, err := g.api("--paginate", "--jq", reviewsJQ, "pulls/"+strconv.Itoa(n)+"/reviews?per_page=100")
	if err != nil {
		return nil, err
	}
	found, err := decodeLines[sweptComment](out)
	return sweptTargets(found, true), err
}

// sweptTargets turns listed comments into targets.
func sweptTargets(found []sweptComment, review bool) []Target {
	targets := make([]Target, len(found))
	for i, s := range found {
		targets[i] = CommentTarget(parentNumber(s.Parent), s.Body, Comment{
			ID: s.ID, Author: s.Author, URL: s.URL, Review: review, Root: s.InReplyTo, CreatedAt: s.CreatedAt,
		})
	}
	return targets
}

// parentNumber is the issue or PR number at the end of an API URL.
func parentNumber(url string) int {
	n, _ := strconv.Atoi(url[strings.LastIndex(url, "/")+1:])
	return n
}

// CommentTarget builds the target for comment c on issue or PR n. A review
// reply's thread root defaults to the comment itself.
func CommentTarget(n int, body string, c Comment) Target {
	if c.Root == 0 {
		c.Root = c.ID
	}
	return Target{Number: n, Body: body, Comment: &c}
}
