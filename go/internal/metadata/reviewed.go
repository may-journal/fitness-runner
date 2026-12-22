package metadata

import (
	"context"
	"fmt"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/internal/reviewpage"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// reviewEntry is the changelog heading that this check's release notes hold.
const reviewEntry = "### 2026.12.21.1846"

// openFindings names each open finding on the review page an agent published
// on its own PR t. No one else's PR is judged.
func openFindings(t target, gh aftereffect.Client) []string {
	if t.Author != agentAccount {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), PushDeadline)
	defer cancel()
	page, err := reviewpage.Published(ctx, prartifact.PR{Repo: gh.Repo(), Number: t.Number}, t.Author)
	if err != nil {
		return []string{readFailure(fmt.Sprintf("cannot read the review page: %v; rerun this check", err), err)}
	}
	links, err := reviewpage.Open(page)
	if err != nil {
		return []string{fmt.Sprintf("cannot read the review page: %v; publish it again with `fitness review publish %d`", err, t.Number)}
	}
	var errs []string
	for _, link := range links {
		errs = append(errs, fmt.Sprintf("the review page lists an open finding: %s; fix or answer it, then run `fitness review publish %d`, which also reruns this check", link, t.Number))
	}
	return errs
}
