### 2026.11.29.1130

> pr-check, plan-check, close-check and branch-check report an unreachable GitHub as info, so they run in a sandbox.

- Feat: `branch-check` reports a GitHub, git, shallow-clone or missing base commit read error as info. Two open PRs for a branch still fail.
- Feat: `pr-check`, `plan-check` and `close-check` report an unreachable GitHub, and a missing event payload file, as info with exit 0.
- Feat: a linked issue, a changelog read or an Epic's sub-issues that GitHub cannot be reached for counts as info, not a finding.
- Test: requirements 0005, 0006 and 0007 prove each case. The add-requirements skill gains Vitest and Jest.
- Fix: `fitness-ci` sets an env string on its `go install` call, so `pr-check` installs a just-pushed head straight from GitHub.
