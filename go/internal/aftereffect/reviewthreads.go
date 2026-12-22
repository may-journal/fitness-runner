package aftereffect

import (
	"strconv"
	"strings"
)

// ReviewThread is one inline review thread on a pull request.
type ReviewThread struct {
	// PullAuthor opened the pull request.
	PullAuthor string `json:"pullAuthor"`
	Resolved   bool   `json:"resolved"`
	Path       string `json:"path"`
	// Line is the line the thread hangs on, 0 for a whole file.
	Line int `json:"line"`
	// Finding is the comment that opened the thread.
	Finding ThreadComment `json:"finding"`
	// Latest are the thread's newest comments, oldest first. A short thread's
	// include Finding.
	Latest []ThreadComment `json:"latest"`
}

// ThreadComment is one comment in a review thread.
type ThreadComment struct {
	URL    string `json:"url"`
	Body   string `json:"body"`
	Author string `json:"author"`
	// Bot marks a comment an app wrote.
	Bot bool `json:"bot"`
}

// threadsQuery lists a pull request's review threads, 100 a page.
const threadsQuery = `query($owner: String!, $name: String!, $number: Int!, $endCursor: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      author { login }
      reviewThreads(first: 100, after: $endCursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          isResolved path line originalLine
          finding: comments(first: 1) { nodes { url body author { login __typename } } }
          latest: comments(last: 20) { nodes { url body author { login __typename } } }
        }
      }
    }
  }
}`

// threadsFilter shapes each listed thread as a ReviewThread.
const threadsFilter = `def said: {url, body, author: (.author.login // ""), bot: (.author.__typename == "Bot")};
	.data.repository.pullRequest | (.author.login // "") as $by | .reviewThreads.nodes[]
	| {pullAuthor: $by, resolved: .isResolved, path, line: (.line // .originalLine // 0),
		finding: (.finding.nodes[0] | said), latest: [.latest.nodes[] | said]}`

// ReviewThreads lists the inline review threads on pull request n, in the
// order they were opened.
func (g Client) ReviewThreads(n int) ([]ReviewThread, error) {
	owner, name, _ := strings.Cut(g.repo, "/")
	out, err := g.gh("api", "graphql", "--paginate", "-f", "query="+threadsQuery,
		"-f", "owner="+owner, "-f", "name="+name, "-F", "number="+strconv.Itoa(n), "--jq", threadsFilter)
	if err != nil {
		return nil, err
	}
	return decodeLines[ReviewThread](out)
}
