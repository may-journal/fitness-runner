### 2026.12.24.0310

> Every job a private repo can start runs on its own runner, and none bills Actions minutes.

- Fix: the Dependabot, approve, release and Auto-merge jobs join the self-hosted `fitness` group in a private repo.
- Fix: a public repo's jobs and a fork's own runs, a deleted fork's too, stay on GitHub machines in every workflow.
- Fix: a job that reads a secret installs the pinned release first, in its own folder, and checks out no PR code.
- Fix: a private repo can name another runner label only outside `may-journal`. Approve jobs run one at a time in each repo.
- Test: 0007.2 reads every workflow and fails when a private repo's job names a GitHub machine.
