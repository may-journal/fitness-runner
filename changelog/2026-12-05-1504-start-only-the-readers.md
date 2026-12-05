### 2026.12.05.1504

> One edited file starts only the checks that read it, and the Claude Code edit hook answers sooner.

- Perf: a reused pass is keyed on the files its check reads, so one edited file starts only the checks that read it.
- Perf: a run names each file by the blob in git's index and reads only changed files.
- Fix: a check that reads the commit message never reuses a pass.
- Perf: the Claude Code edit hook runs its checks in its own process, and macOS git calls skip the launcher.
- Test: requirement 0003.3 proves a changed file starts exactly the checks that read it.
