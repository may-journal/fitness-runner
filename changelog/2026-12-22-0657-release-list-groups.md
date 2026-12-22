### 2026.12.22.0657

> A release PR that ships eight or more entry files passes `pr-check`, since no list in it holds more than eight items.

- Fix: the release PR's `## Changelog` puts its entry links in numbered groups of at most eight once one list would hold more.
- Docs: requirement 0008.4 says no list in the release PR holds more than eight items.
- Test: requirement 0008.4 writes release PR bodies linking seven, eight and eleven entry files newest first, and each, judged as a blob, passes `prose-budget`.
