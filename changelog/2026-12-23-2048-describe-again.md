### 2026.12.23.2048

> A busy machine no longer makes a check run without the scope, stage and profile it declares.

- Fix: a check that takes over two seconds to answer `--describe` is asked once more, with ten seconds to answer.
- Fix: a check whose `--describe` fails is asked once a run, not again for each reader of its metadata.
- Fix: the note on a check without metadata says either its exit code or that it ran past the limit.
- Docs: requirement 0003.1 says a busy check starts with its settings, and the `go/check` page names the second try.
- Test: requirement 0003.1 runs a check that answers after three seconds, one that never answers and one that exits 3.
