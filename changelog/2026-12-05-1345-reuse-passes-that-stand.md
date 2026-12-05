### 2026.12.05.1345

> A run on an unchanged repo starts only the checks that read GitHub or run tests.

- Perf: a local run reuses a check's last clean pass while its program, its inputs and every tracked file stay the same.
- Feat: a check sets `cache` to `never` to run every time, and `FITNESS_NO_CACHE` makes a run start every check.
- Perf: `local-branch` starts its issue and open-heads reads beside its PR read, and its git reads side by side.
- Perf: an installed check's `--describe` answer is kept beside its program, and a run starts its opening git reads sooner.
- Test: requirement 0003.3 proves a pass is reused, a changed file starts every check again, and GitHub Actions reuses none.
