### 2026.11.30.0200

> issue-check no longer calls an Epic's cross-repo sub-issues missing when its token cannot list them.

- Fix: an Epic's listed issue in another repository is read for its own parent.
- Fix: the workflow token's sub-issue list leaves out other private repositories.
- Fix: a listed issue in a repository the token cannot read is info, not a finding.
- Test: requirement 0006 proves a vouched, an unreadable and a truly missing cross-repo sub-issue.
