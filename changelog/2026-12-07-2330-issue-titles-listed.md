### 2026.12.07.2330

> A manual issue-check run judges each open issue's real title, so a Plan titled `[Plan]` passes its kind label check.

- Fix: issue-check reads each listed issue's title when it judges every open issue of a kind.
- Fix: the issue-check tests give each issue a title that agrees with its kind label.
- Fix: an Epic or Plan the release tests judge passes `issue-kind-label` once its title names its kind.
