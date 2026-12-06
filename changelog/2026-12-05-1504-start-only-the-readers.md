### 2026.12.05.1504

> One edited file starts only the checks that read it, and the Claude Code edit hook answers sooner.

- Perf: a reused pass is keyed on its check's files, each named by git's index blob, so an edit starts only their readers.
- Fix: a check reading the commit message never reuses a pass, and the edit hook returns to its folder and variables.
- Perf: the edit hook runs checks in its own process, reads each describe answer once, and macOS git skips the launcher.
- Test: 0003.3 proves a changed file starts exactly its readers, and 0005.7 that the hook logs where it started.
- Docs: the check protocol and the development notes write colons for their em dashes.
