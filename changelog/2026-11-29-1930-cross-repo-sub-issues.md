### 2026.11.29.1930

> issue-check no longer calls an Epic's cross-repo sub-issues missing when its token cannot list them.

- Fix: an Epic's listed issue in another repository is read for its own parent, as the token cannot list private ones.
- Fix: a listed issue that is gone or forbidden reads as info, while other read errors, such as a rate limit, stay findings.
- Test: requirement 0006 proves a vouched, an unreadable, a failed-read and a truly missing cross-repo sub-issue.
