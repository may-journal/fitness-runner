package metadata

import (
	"context"
	"fmt"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
)

// pageRelease is the repo whose releases carry the page checks. statusEntry is
// the changelog heading that the status page check's release notes hold.
const (
	pageRelease = "may-journal/fitness-runner"
	statusEntry = "### 2026.12.21.1900"
)

// newPagesOnly is errs when the PR was opened after the release whose notes
// hold entry. An older PR passes, and so does each PR while no release does.
func newPagesOnly(entry, opened string, errs []string) []string {
	if len(errs) == 0 {
		return nil
	}
	released, err := aftereffect.RepoClient(context.Background(), pageRelease).FirstReleaseWith(entry)
	switch {
	case err != nil:
		return []string{readFailure(fmt.Sprintf("cannot tell when the page check was released: %v", err), err)}
	case released == "" || opened <= released:
		return nil
	}
	return errs
}
