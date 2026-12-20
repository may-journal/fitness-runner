### 2026.12.20.1700

> The requirement tests pass again now that compile-in-hooks notes info on a repo with nothing to build.

- Test: requirement 0004.1 checks a run's check count, so an info note no longer fails it.
- Test: the run must still exit 0, which no failed check allows.
- Test: a summary of "All 90 checks passed" and one of "89 of 90 checks passed, 1 info" both match.
