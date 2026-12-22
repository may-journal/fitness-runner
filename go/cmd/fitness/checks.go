package main

import (
	localBranchCheck "github.com/may-journal/fitness-runner/go/cmd/fitness-check-local-branch"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/comments"
)

// localBranchMain is local-branch's entry point, whose describe metadata
// the engine runs its own judgment under.
var localBranchMain = localBranchCheck.Main

// localBranchDoc is local-branch's rule, its package comment.
func localBranchDoc() string {
	return comments.Unnamed("Command "+checkkit.BinPrefix+localBranch, comments.Opening(localBranchCheck.Source))
}
