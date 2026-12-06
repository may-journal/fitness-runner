### 2026.12.06.0225

> A warm run reuses the test runners' passes, and a filename check waits only for a new, moved or deleted path.

- Perf: a test runner reuses its last clean pass while none of its declared files change, outside Actions and without `FITNESS_NO_CACHE`.
- Feat: `cache: names` marks a check that reads only paths and their presence on disk, and `cache: files` lets a script reuse its pass.
- Perf: the repo's `generated` check declares the files it reads, and `git diff-files` starts while the run picks its checks.
- Fix: `scripts/bench-runs.sh` drops hyperfine's per run variables, and the bench scripts time two builds of the checks, masking local check builds.
- Test: 0003.3 proves a test runner, a names check and a script start again only for the files they declare.
