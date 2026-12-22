### 2026.12.21.1846

> A self-review's summary sits on one page of the PR, and its findings stay inline comments that must be settled.

- Feat: `fitness review publish` puts the summary on the PR's `review` artifact and links each finding as fixed, answered or open.
- Feat: publishing that page reruns a failed pr-check.
- Feat: `fitness pr-check` fails an agent's PR while that page lists an open finding, once opened after the release that carries this.
- Test: requirement 0182 publishes a page with an open finding, sees pr-check fail, then pass once the finding is fixed.
