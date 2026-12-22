### 2026.12.22.1618

> A commit behind a silent proxy waits for one 2s probe of GitHub, and the silent network tests stop failing under load.

- Fix: a commit hook's timed-out probe is recorded for a minute, by host and proxy, so the commit's second hook reuses it.
- Test: requirements 0001.3 and 0005.3 count requests and probes, and the silent server times how long each connection is held.
- Test: the lookup may hold the silent API under 6s, the probe under 3s, and a run that took 30s fails.
- Docs: requirements 0001.3, 0005.3 and 0017.3 each gain or change a line, and four 0005 lines shrink to fit its word budget.
- Test: `scripts/requirement-times.sh` records each test's mean share of shard wall time in whole seconds, and `tests/requirements-shard.sh` breaks ties to the lighter shard.
