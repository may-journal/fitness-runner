### 2026.12.24.2335

> A check that found nothing to read shows as skipped, so "passed" always means it judged something.

- Fix: a check that passes with zero files shows `skipped` in the table and the JSON.
- Fix: a `Skipped (judged no files)` line names each one after the table.
- Test: requirement 0003.3 runs a check that judges nothing beside one that judges two files.
