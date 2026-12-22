package metadata

import (
	"context"
	"fmt"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
)

// pageRelease is the repo whose release carries this check, and pageEntry the
// changelog heading that release's notes hold.
const (
	pageRelease = "may-journal/fitness-runner"
	pageEntry   = "### 2026.12.21.1900"
)

// newPagesOnly is errs when the PR was opened after the release that carries
// this check. An older PR passes, and so does each PR while no release does.
func newPagesOnly(opened string, errs []string) []string {
	if len(errs) == 0 {
		return nil
	}
	released, err := aftereffect.RepoClient(context.Background(), pageRelease).FirstReleaseWith(pageEntry)
	switch {
	case err != nil:
		return []string{readFailure(fmt.Sprintf("cannot tell when the status page check was released: %v", err), err)}
	case released == "" || opened <= released:
		return nil
	}
	return errs
}
