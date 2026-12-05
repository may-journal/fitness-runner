package metadata

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
)

// branchHint is what local-branch read for one branch last time. It only
// says which reads to start early, and every judgment reads GitHub anew.
type branchHint struct {
	// Repo is the base repo of the branch's PR.
	Repo string `json:"repo"`
	// Issues are the issues read there, and Heads says whether the open
	// pull requests' heads were read too.
	Issues []int `json:"issues"`
	Heads  bool  `json:"heads"`
}

// same reports whether two hints start the same reads.
func (h branchHint) same(other branchHint) bool {
	return h.Repo == other.Repo && h.Heads == other.Heads && slices.Equal(h.Issues, other.Issues)
}

// hintFile is where the cache keeps the hint for branch of the checkout at
// root, or "" without a cache folder.
func hintFile(root, branch string) string {
	cache, err := distribution.CacheDir()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(root + "\x00" + branch))
	return filepath.Join(cache, distribution.BranchHintsFolder, hex.EncodeToString(sum[:])+".json")
}

// readHint returns the hint kept for branch, empty when none is. A push
// reads none, since its gate hands over what it read.
func readHint(root, branch string) branchHint {
	var hint branchHint
	file := hintFile(root, branch)
	if file == "" || os.Getenv("FITNESS_INTERNAL_HOOK") == "pre-push" {
		return hint
	}
	if raw, err := os.ReadFile(file); err != nil || json.Unmarshal(raw, &hint) != nil {
		return branchHint{}
	}
	// A hint in use stays new, so the cache's prune keeps it.
	now := time.Now()
	_ = os.Chtimes(file, now, now)
	return hint
}

// keepHint saves what this run read for branch when it differs from was.
// A failed write only costs the next run its early start.
func keepHint(root, branch string, was, now branchHint) {
	file := hintFile(root, branch)
	if raw, err := json.Marshal(now); file != "" && !was.same(now) && err == nil {
		writeHint(file, raw)
	}
}

// writeHint puts raw at file through a rename, so no run reads half of it.
func writeHint(file string, raw []byte) {
	if os.MkdirAll(filepath.Dir(file), 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".hint-*")
	if err != nil {
		return
	}
	_, err = tmp.Write(raw)
	if err = cmp.Or(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
}

// startHinted starts the reads hint names, beside the PR read that says
// whether the branch still needs them.
func startHinted(ctx context.Context, hint branchHint, clients repoClients) {
	if hint.Repo == "" {
		return
	}
	gh := clients.get(ctx, hint.Repo)
	go readIssues(hint.Issues, gh)
	if hint.Heads {
		go gh.OpenHeads()
	}
}
