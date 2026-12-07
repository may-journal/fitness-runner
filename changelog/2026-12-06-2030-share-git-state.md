### 2026.12.06.2030

> A run asks git once what several checks would each ask, and hands every check the answer.

- Perf: the runner asks `git check-attr` once for the `linguist-generated` mark of every file the run judges, and shares the answers in `FITNESS_GENERATED_FILES`.
- Perf: it answers the HEAD commit and origin URL calls once and shares them in `FITNESS_GIT_ANSWERS`, which `gitx` reads before it runs git.
- Fix: local Go checks build with `-buildvcs=false`, so the build's `git status` no longer leaves the shared lists stale.
- Test: 0003.4 proves two checks asking for those see git asked once.
