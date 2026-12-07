### 2026.12.06.2215

> `local-branch` reads GitHub side by side and only what it needs, and keeps nothing between runs.

- Perf: one GraphQL read finds the branch's open PR with the issues it closes, so judging its Plans reads none again.
- Perf: a branch adding an entry file reads the open PR heads beside that read, and each lower PR's entries from git.
- Perf: it runs the PR body checks side by side, and handshakes of different checks no longer wait on one lock.
- Fix: it keeps no `branch-hints` reads or unneeded heads reads, and `index-key` retries while publishing deletes the index.
- Test: 0005.5 proves a PR read brings no issue read; 0005.7 shows Claude the red checks; `scripts/bench-runs.sh` adds `branch`.
