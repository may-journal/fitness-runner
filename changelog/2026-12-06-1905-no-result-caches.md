### 2026.12.06.1905

> Every run starts each check it reaches at once and judges afresh, so no old pass stands in.

- Refactor: a run reuses no earlier pass, test runners included, and saves no `--describe` answer; `cache` and `FITNESS_NO_CACHE` are gone.
- Perf: a released check's install saves the describe line its release published, which runs read in place of asking.
- Perf: every check starts at once, GitHub and network readers first, so none waits for a free slot.
- Chore: drop the `Names` field of a local Go check and `scripts/reuse-cases.sh`; the daily prune deletes the `results` and `describes` folders.
- Test: 0003.3 and 0003.4 prove each run starts every check afresh and at once, and 0002.4 proves a published describe line stands in.
