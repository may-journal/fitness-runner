### 2026.12.06.1905

> Every run starts each check it reaches and asks it for its metadata, so no old pass stands in.

- Refactor: a run reuses no earlier pass, test runners included, and saves no `--describe` answer; `cache` and `FITNESS_NO_CACHE` are gone.
- Perf: every `--describe` handshake starts at once, so asking every check takes as long as the slowest answer.
- Chore: drop the `Names` field of a local Go check and `scripts/reuse-cases.sh`; the daily prune deletes the `results` and `describes` cache folders.
- Docs: the check protocol says every run judges afresh, and `scripts/bench-runs.sh` adds a `nocache` case.
- Test: 0003.3 proves a second run starts every check and asks each program for its metadata again.
