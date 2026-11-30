### 2026.11.30.0119

> branch-check reports an unreadable base commit as info.

- Fix: a base commit the clone cannot read, or a PR response with none, is info as an environment error, not a finding.
- Fix: `branch-check` no longer fails a fork PR whose base commit is missing locally.
- Test: requirement 0005 proves the info line for that fork case.
