### 2026.12.16.1634

> When no check could run, comment-check says so and why, and never tells the author their text broke the rules.

- Fix: a check that gives no result says why it could not run, such as a release index GitHub did not answer.
- Fix: comment-check replies that the checks could not run, with no failure verdict or thumbs-down; the next run with results replaces that reply.
- Fix: when other checks did judge the text, a check with no result still fails it as before.
- Fix: issue-check says the same and leaves the issue's verdict labels as they were.
- Test: 0006.3 judges a comment while the check release index is unreachable, then once it is back, with the embedded index naming the checks.
