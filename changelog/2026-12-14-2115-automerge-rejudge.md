### 2026.12.14.2115

> An approved native stack merges once its last check passes, with no one rerunning Auto-merge by hand.

- Fix: Auto-merge drops its own job and the run that just passed from the checks it judges, by run ID.
- Fix: a check GitHub lists without a final status counts as running, never as failing.
- Feat: a passing PR workflow run, not a push run, judges again the open native stack holding its PR.
- Feat: a stack's waits notice names each check that failed, as `#2 is not green: CI / fitness FAILURE`.
- Test: 0007.6 replays a stack whose running check then passes, and 0007 says PR for a green release or dependency change.
