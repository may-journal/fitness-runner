### 2026.12.14.0300

> pr-check runs every check it fetches side by side, with no crash and no lost check.

- Fix: pr-check no longer stops with "concurrent map writes" while it fetches checks side by side.
- Fix: pr-check no longer reports "no result from the check" for a check it fetched.
- Fix: the GitHub commands still download the checks they run side by side, each once.
- Fix: checks fetched side by side read a stale check release index once, and a local check builds without holding them up.
- Test: requirement 0002 runs pr-check with every body check pinned and none cached.
