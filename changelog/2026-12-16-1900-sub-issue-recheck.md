### 2026.12.16.1900

> Closing or reopening a sub-issue rejudges its parent Epic, so a stale verdict no longer waits for a hand-run recheck.

- Fix: `issue-check` also judges the parent Epic of an issue that closed or reopened, as Actions has no sub-issue event.
- Fix: the `issue-check` workflow runs on `closed` issues too, and skips dupe-check on them.
- Fix: a parent that cannot be read is noted, and no parent is checked, so a close never fails.
- Test: 0006.5 closes and reopens a sub-issue and finds its parent Epic rejudged.
- Docs: requirement 0006.5 lists the parent rejudge, and this entry's file name spells sub-issue for the release notes.
