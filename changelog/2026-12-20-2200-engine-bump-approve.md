### 2026.12.20.2200

> A green engine bump that moves only the engine by a patch or minor version is approved with no person.

- Feat: `release-approve.yml` takes `kind: engine`, which checks the bump, waits for green checks and approves it.
- Feat: `check-engine-bump` passes only the automation App's `deps/fitness-runner-*` PR whose every commit GitHub signed.
- Feat: it allows `go.mod`, `go.sum` and one new changelog entry, and only the engine's version may move in them.
- Feat: a major bump, a move back, a pre-release or a move of any other module goes to a person.
- Fix: git ignores the `fitness-ci` binary that a local build writes into `go/`.
