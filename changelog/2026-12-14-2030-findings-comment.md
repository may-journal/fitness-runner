### 2026.12.14.2030

> A reviewer opens a failing check's findings page straight from the PR, with no zip to download from the Actions run.

- Feat: the reports action keeps each of the first five findings pages as its own artifact.
- Feat: given a `github-token`, each job posts one PR comment linking each failed check's page, edited in place later.
- Feat: a run with no page posts no comment, and a page past the fifth or whose upload failed links the reports.
- Build: the shared CI passes its token, and the suite caller grants `pull-requests: write` for the comment.
- Test: 0013.4 proves the comment links each page once, updates in place and is skipped without findings.
