package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// rerunPRCheck reruns pr's failed pr-check at commit head, since publishing a
// page starts no workflow. Each note it prints opens with command.
func rerunPRCheck(ctx context.Context, command string, pr prartifact.PR, head string) {
	done, err := aftereffect.RepoClient(ctx, pr.Repo).RerunPRCheck(pr.Number, head)
	if done.Count > 0 {
		fmt.Fprintf(os.Stderr, "%s: rerunning the failed pr-check (jobs: %d)\n", command, done.Count)
	}
	if len(done.Running) > 0 {
		fmt.Fprintf(os.Stderr, "%s: still running, and may have read the old page: %s; if pr-check fails there, publish again\n", command, strings.Join(done.Running, ", "))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: the page is published; %v\n", command, err)
	}
}
