### 2026.12.14.1300

> The pre-push `local-branch` check judges a stacked PR from its fetched base when that base branch was rewritten.

- Fix: once a stack rebase rewrites its base branch, a stacked PR no longer counts other PRs' entries as its own.
- Fix: a local fetch that is behind GitHub still leaves the PR judged from GitHub's base commit.
- Test: requirement 0006 judges a rebased upper PR whose base commit on GitHub is stale.
