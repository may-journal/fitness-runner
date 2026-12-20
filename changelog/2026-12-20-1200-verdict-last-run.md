### 2026.12.20.1200

> A fitness verdict says when it last ran and what it judged, so nobody needs the run log to trust it.

- Feat: issue-check, plan-check and comment-check verdicts end with a last-run line: the time, the trigger and the checks that judged.
- Feat: pr-check and the other GitHub commands show the same line in their run summary.
- Fix: a rerun keeps the verdict's kind, such as "✅ Plan looks good.", and rewrites the verdict in place.
- Fix: a run by hand sweeping verdicts leaves an unchanged one as it is, and linked issues add no checks to the count.
- Test: requirement 0006.4.1.3 proves an edit rewrites the verdict's last run.
