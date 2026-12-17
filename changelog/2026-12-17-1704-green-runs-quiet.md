### 2026.12.17.1704

> A passing fitness run on GitHub still showed a red error and three warnings.

- Fix: the `fitness-ci` action finds fitness-ci without a step failing, so a fresh runner logs no error.
- Fix: issue and comment events skip the checks cache save, which GitHub always denies on them.
- Fix: every pinned GitHub action moves to its first major on Node 24, so no run warns about Node 20.
- Test: 0007.2 runs both probes, reads the save step and fails on any action pinned below Node 24 or missing from its table.
- Docs: requirement 0007.2.4 says install steps survive outages without false warnings.
