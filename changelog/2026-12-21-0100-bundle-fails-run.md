### 2026.12.21.0100

> A pinned bundle the run cannot trust or get now fails the run, so no green result hides checks that judged nothing.

- Fix: a bundle failing its SHA-256 fails every run, in a terminal, a hook or CI, and a `--blob` run too.
- Fix: a bundle download that fails fails a CI run, while a local hook says why and goes on.
- Fix: each check such a run left out shows as a failed row naming why, as the exit code does.
- Test: requirements 0002.4 and 0002.8 prove both on a built bundle.
