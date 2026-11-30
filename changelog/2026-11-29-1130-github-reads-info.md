### 2026.11.29.1130

> pr-check, plan-check, close-check and branch-check report an unreachable GitHub as info, so they run in a sandbox.

- Feat: `branch-check`, `pr-check`, `plan-check` and `close-check` report an unreachable GitHub, git or payload read as info.
- Feat: a linked issue, a changelog read or an Epic's sub-issues that GitHub cannot be reached for counts as info.
- Fix: an Epic's listed issue in another repository is read for its own parent, so issue-check no longer calls it missing.
- Fix: `fitness-ci` installs a just-pushed head straight from GitHub, so `pr-check` no longer waits on the module proxy.
- Test: requirements 0005, 0006 and 0007 prove each case, and the add-requirements skill gains Vitest and Jest.
