### 2026.12.06.1905

> Every run starts each check it reaches and asks it for its metadata, so no old pass stands in.

- Refactor: a run reuses no earlier pass, test runners included, and saves no `--describe` answer; `cache` and `FITNESS_NO_CACHE` are gone.
- Perf: a released check's install saves the describe line its release published, read in place of asking; other handshakes start at once.
- Chore: drop the `Names` field of a local Go check and `scripts/reuse-cases.sh`; the daily prune deletes the `results` and `describes` cache folders.
- Docs: the check protocol says every run judges afresh, and `scripts/bench-runs.sh` adds a `nocache` case.
- Test: 0003.3 proves a second run starts every check afresh, and 0002.4 proves a published describe line stands in for asking.
