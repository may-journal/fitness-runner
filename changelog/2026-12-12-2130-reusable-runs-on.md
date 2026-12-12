### 2026.12.12.2130

> A private repo outside the org can run the issue, close and comment checks on a hosted runner.

- Fix: the issue, close and comment check workflows run on the label a repo sets in `FITNESS_HOSTED_RUNNER`.
- Fix: a private repo that cannot reach the self-hosted runners sets it to a hosted label.
- Docs: the runner comment in each of the three workflows names the variable.
