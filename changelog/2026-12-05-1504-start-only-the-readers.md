### 2026.12.05.1504

> One edited file starts only the checks that read it, and the Claude Code edit hook answers sooner.

- Perf: a reused pass is keyed on the files its check reads, so one edited file starts only the checks that read it.
- Perf: a run names each file by the blob in git's index and reads only changed files.
- Fix: a check reading the commit message never reuses a pass, and the edit hook returns to its folder and variables.
- Perf: the edit hook runs checks in its own process, reads each describe answer once, and macOS git skips the launcher.
- Test: 0003.3 proves a changed file starts exactly its readers, and 0005.7 that the hook logs where it started.
