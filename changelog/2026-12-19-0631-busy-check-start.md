### 2026.12.19.0631

> A check whose file is briefly busy still starts, so comment-check, issue-check and pr-check no longer lose a check to "text file busy".

- Fix: fitness tries a check's start again for up to 2s while Linux calls its file busy.
- Fix: the runner, the GitHub commands and the installer all start checks this way.
- Fix: a check whose file stays busy names its start error.
- Test: requirement 0003.1 holds a check's file open for writing, then frees it or keeps it busy.
