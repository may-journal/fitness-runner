### 2026.12.06.1758

> A `--json` report places every check on one timeline.

- Feat: the `--json` report gives the run's `start` and each check's process `start` and `end`.
- Docs: `docs/ci.md` and requirement 0003.6 name the timeline the report draws.
- Test: 0003.6 proves each check starts and ends inside the run, and that two checks overlap.
