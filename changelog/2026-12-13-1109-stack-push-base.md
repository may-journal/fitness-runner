### 2026.12.13.1109

> Pushing a native stack counts only each PR's own changelog entry.

- Fix: a push that also moves a PR's base branch diffs the PR from that pushed tip.
- Fix: the Plan trailers and commits of a rebased stack's upper PR no longer include the lower PR's.
- Docs: requirement 0006 states it.
