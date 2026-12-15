### 2026.12.15.0330

> A burst of comments on one issue or PR leaves one Comment check run, which judges every comment in the burst.

- Feat: the `one-run-per-thread` input keys the concurrency group on the issue or PR number; a skipped author's run stays apart.
- Feat: its newest run reads the runs named `Comment check #<number>` and judges comments its cancelled runs never did.
- Fix: the job runs on `ubuntu-24.04-arm` and takes its caller's permissions; the release moves the `v1` tag.
- Test: 0006.3 replays a PR whose older runs were cancelled and checks both comments are judged.
- Test: 0006.1 expects the new `pr-native-stack` check among those a text skips when it names no PR.
