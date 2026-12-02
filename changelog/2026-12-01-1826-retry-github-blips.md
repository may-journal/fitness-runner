### 2026.12.01.1826

> A short GitHub outage no longer turns pr-check red, so a release PR is approved on its first run.

- Fix: `fitness-ci install-source` tries `go install` again when GitHub is out of reach or answers 5xx or 429.
- Fix: in Actions, `pr-check` and the other GitHub checks retry a read after a dropped connection, 5xx or 429, never a write.
- Fix: a local push never waits out a dead network, and an unexpected EOF or GraphQL 5xx counts as a blip.
- Test: requirements 0006.7 and 0007.2 prove a passing outage is tried again and a refusal is not.
