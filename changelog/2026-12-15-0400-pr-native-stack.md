### 2026.12.15.0400

> `pr-check` fails a PR that says it is stacked unless GitHub shows it in a native stack.

- Feat: `PRBodyChecks` holds `pr-native-stack`, so `pr-check` and the Claude Code hook give it each PR body.
- Feat: `pr-check` passes `pr-native-stack` the PR's title with `--title` and the PR with `--pr owner/repo#N`.
- Test: 0015.1 replays GitHub's stacks for a plain PR, a stacked title and a PR a native stack holds.
- Test: the `prBodyChecks` string list in 0002.4 holds `pr-native-stack` beside the cspell and markdown checks.
