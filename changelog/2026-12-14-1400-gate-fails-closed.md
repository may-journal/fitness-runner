### 2026.12.14.1400

> A pre-push Plan gate that cannot finish refuses the push and names why, never passes it as info.

- Fix: pre-push runs `local-branch` as a required check, so a killed, never started or silent run refuses the push.
- Fix: pre-push drops a deadline inherited from a Claude hook, and a required check a deadline cuts fails its row.
- Fix: pre-push refuses a push the Plan gate must judge when GitHub does not answer, naming the host and proxy.
- Test: requirement 0005 pushes a PR closing an unapproved Plan with `local-branch` killed, a deadline set and GitHub unreachable.
- Test: requirement 0003 sees a push behind a silent proxy refused, where it once passed with info.
