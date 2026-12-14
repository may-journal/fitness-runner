### 2026.12.13.1800

> An approved, green native stack merges by itself, even when GitHub cancelled a duplicate run of one of its checks.

- Fix: auto-merge judges each check by its newest run, so a run cancelled for a newer one no longer holds a stack back.
- Fix: a queued run, which has no start time yet, counts as its check's newest run.
- Fix: auto-merge gives checks the approval started 90 seconds to end before it decides a stack waits.
- Fix: the required Auto-merge and Fitness suite workflows cancel no run, so GitHub reports no cancelled required run.
