### 2026.12.30.1015

> A private repo can share its checks even when it has more than one.

- Fix: `fitness share` no longer counts `check`, `main.go` or `main_test.go` as private names, since every check has them.
- Fix: a path to one, such as `fitness/pay-rule/check`, is still private and still stops the share.
- Test: a repo with other checks beside the shared one proves both.
