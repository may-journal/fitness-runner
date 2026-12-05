### 2026.12.05.1229

> A full run starts its checks in half the time, and the edit hook answers in half the time.

- Perf: a compiled check's `--describe` answer stays in the cache until its file changes, so no run asks twice.
- Perf: checks that wait on the network start first and hold no slot, and the probe runs beside the setup.
- Perf: views are built as a stream, and a Go file's line comments no longer search to its end.
- Perf: `local-branch` reads its issues and open heads side by side, and a scoped run probes no network it never reads.
- Test: requirement 0002.3 proves a check program put under another's name is described anew.
