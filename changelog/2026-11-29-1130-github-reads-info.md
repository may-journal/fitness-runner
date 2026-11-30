### 2026.11.29.1130

> pr-check, plan-check, close-check and branch-check report an unreachable GitHub as info, so they run in a sandbox.

- Feat: `branch-check` reports a GitHub, git, shallow-clone or missing base commit read error as info. Two open PRs for a branch still fail.
- Feat: `pr-check`, `plan-check` and `close-check` report an unreachable GitHub, and a missing event payload file, as info with exit 0.
- Feat: a linked issue, a changelog read or an Epic's sub-issues that GitHub cannot be reached for counts as info, not a finding.
- Test: requirements 0005 and 0006 prove each case, and an issue that is gone still fails.
- Docs: the add-requirements skill gains a Vitest and Jest section.
