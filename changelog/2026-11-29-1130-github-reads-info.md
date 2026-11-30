### 2026.11.29.1130

> pr-check, plan-check, close-check and branch-check report an unreachable GitHub as info, so they run in a sandbox.

- Feat: `branch-check` reports a GitHub, git or shallow-clone read error as info. Two open PRs for a branch still fail.
- Feat: `pr-check`, `plan-check` and `close-check` report an unreachable GitHub, and a missing event payload file, as info with exit 0.
- Feat: a linked issue, a changelog read or an Epic's sub-issues that GitHub cannot be reached for counts as info, not a finding.
- Test: requirement 0006 proves each case, and an issue that is gone still fails.
- Test: the product edit trap and the `adder` fixture change an acceptance and wrap `vitestFile` tests in a describe.
