### 2026.12.01.1826

> A short GitHub outage no longer turns pr-check red, so a release PR is approved on its first run.

- Fix: `fitness-ci install-source` tries `go install` again when GitHub is out of reach or answers 5xx or 429.
- Fix: `pr-check` and the other GitHub checks try a read again on a dropped connection, 5xx or 429, and never retry a write.
- Test: requirements 0006.7 and 0007.2 prove a passing outage is tried again and a refusal is not.
