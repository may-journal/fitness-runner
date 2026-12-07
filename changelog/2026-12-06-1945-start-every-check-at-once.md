### 2026.12.06.1945

> A run starts every check at once, so it takes as long as its slowest check.

- Perf: the pool has no slot limit, so no check waits for another to end.
- Perf: the checks that read GitHub or the network start first, then the test runners, then the rest.
- Test: 0003.4 proves two fast checks per core and a test runner all start before the first ends.
- Test: 0005.7 stops the start hook on two checks that run past its deadline.
