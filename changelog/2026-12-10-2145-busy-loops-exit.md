### 2026.12.10.2145

> An interrupted requirement test run leaves no busy loops behind.

- Fix: the shells that keep every CPU busy in the 0003 tests stop once their test process is gone.
- Fix: a killed or timed-out run, which skips its cleanup, no longer keeps every core busy.
- Docs: the `busyCPUs` comment says why each shell watches its parent.
