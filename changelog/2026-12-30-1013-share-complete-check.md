### 2026.12.30.1013

> A shared check passes the shared repo's own rules without edits by hand.

- Fix: `fitness share` adds the `doc.go` that each shared check has, and runs the check as the others run.
- Fix: the changelog entry it writes has three bullets, the fewest that repo takes.
- Feat: the check SDK has `Shared`, which says that a check reads the repo's files.
