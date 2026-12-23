### 2026.12.21.2330

> Each commit's fitness findings and eval scores open on the PR itself, with no zip to download.

- Feat: a fitness job publishes its findings as one page on the PR's Artifacts tab, tied to the commit it judged.
- Feat: a clean job updates its page from an earlier commit to say the new commit has no findings.
- Feat: where GitHub refuses the page, the job still passes, and the comment links each findings page as before.
- Feat: `sh scripts/bug-set.sh publish` puts the summed scores of bug sets on a PR as its `eval-scores` page.
- Test: requirement 0180 runs the new steps against a stand-in GitHub.
