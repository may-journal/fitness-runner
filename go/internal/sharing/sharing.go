// Package sharing offers one of a repo's own checks to every repo, as `fitness
// share` does.
//
// Survey sorts the repo's checks by what sharing each one takes, and posts
// nothing. Lift copies one Go check into a clone of the checks repo, builds
// it there and runs its tests. Send then pushes that copy to the author's
// fork and opens a Plan and a draft pull request.
//
// Nothing leaves the machine before Send, which the command calls only once
// the author says yes.
package sharing

import (
	"slices"

	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// State is what sharing a check takes.
type State string

// The states of a check, as `fitness share --json` spells them.
const (
	// Ready is a Go check, which moves as it is.
	Ready State = "ready"
	// Port is a check in another language, which must become Go first.
	Port State = "needs-go"
	// Shared is a check whose name every repo already gets.
	Shared State = "shared"
	// Own is a check that proves this repo's own requirement.
	Own State = "own"
)

// States lists each state in the order a survey shows them.
var States = []State{Ready, Port, Shared, Own}

// StateOf is what sharing c takes, where shared names the installed checks.
func StateOf(c repocheck.Check, shared []string) State {
	switch {
	case c.Paired():
		return Own
	case slices.Contains(shared, c.Name):
		return Shared
	case c.Source != "":
		return Ready
	}
	return Port
}
