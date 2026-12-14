### 2026.12.14.1300

> The pre-push `local-branch` check judges a stacked PR from its fetched base when that base branch was rewritten.

- Fix: after a stack rebase rewrites its base branch, a stacked PR no longer counts other PRs' entries as its own.
- Fix: of the two rewritten bases, the check takes the one the PR's branch holds, whichever this clone fetched.
- Test: requirement 0006 judges a rebased upper PR whose fetched base or GitHub base commit is stale, and one whose fetch is behind.
