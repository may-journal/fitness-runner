package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/may-journal/fitness-runner/go/internal/metadata"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/lang/node"
)

// networkEnv returns env entries (checkkit.NetworkEnv, GOPROXY=off) when a
// check reads the network and GitHub's API host is silent. With every check
// installed it leaves them to lateNetworkEnv, and an unscoped run starts the
// probe here.
func networkEnv(root string, checks []resolved, msg string, scoped bool) []string {
	lateProbe = probePlan{}
	if !slices.ContainsFunc(checks, func(c resolved) bool { return readsNetwork(root, c, msg) }) {
		return nil
	}
	if slices.ContainsFunc(checks, func(c resolved) bool { return c.pending }) {
		return offlineEnv()
	}
	lateProbe = probePlan{owed: true, root: root, msg: msg}
	if !scoped {
		go metadata.UnreachableGitHub()
	}
	return nil
}

// probePlan is the probe networkEnv left for the start of the checks, with
// what readsNetwork asks of each.
type probePlan struct {
	owed      bool
	root, msg string
}

// lateProbe is the plan of the run's last networkEnv call.
var lateProbe probePlan

// lateNetworkEnv waits for the probe and returns the entries networkEnv
// left. A run that reaches no check reading the network makes no connection.
func lateNetworkEnv(checks []resolved) []string {
	plan := lateProbe
	if !plan.owed || !slices.ContainsFunc(checks, func(c resolved) bool { return readsNetwork(plan.root, c, plan.msg) }) {
		return nil
	}
	return offlineEnv()
}

// offlineEnv is the env entries naming GitHub's API host as unreachable, or
// none when it answered the probe.
func offlineEnv() []string {
	host := metadata.UnreachableGitHub()
	if host == "" {
		return nil
	}
	return []string{checkkit.UnreachableEnv(host), "GOPROXY=off"}
}

// readsNetwork reports whether check reads the network in this run, such as
// live GitHub metadata or a package.json lookup.
func readsNetwork(root string, check resolved, msg string) bool {
	switch check.name {
	case "dependency-currency":
		_, err := os.Stat(filepath.Join(root, node.Manifest))
		return err == nil
	case "issue-link-once":
		return len(gitx.MessageLinks(msg, gitx.OriginSlug(root))) > 0
	}
	return readsOnline(check.desc) && !atCommit(check.name)
}

// readsOnline reports whether desc reads GitHub or requires the network.
func readsOnline(desc checkkit.Describe) bool {
	return onlineRequirement(desc) != ""
}

// atCommit reports whether this run is pre-commit's and leaves check out.
func atCommit(check string) bool {
	return os.Getenv("FITNESS_INTERNAL_HOOK") == "pre-commit" && skipsAtCommit(check, false)
}

// gateOnline reports whether GitHub's API host answered the probe, so the
// pre-push gate can read its Plans. When it did not, it prints one refusal
// naming the host, since a gate that cannot judge must not pass a push.
func gateOnline() bool {
	host := metadata.UnreachableGitHub()
	if host == "" {
		return true
	}
	fmt.Fprintln(os.Stderr, "pre-push: "+checkkit.Unanswered(host)+", so the Plan gate cannot judge this push; check the network or proxy, then push again.")
	return false
}
