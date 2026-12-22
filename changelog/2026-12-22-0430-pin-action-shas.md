### 2026.12.22.0430

> A moved tag on another publisher's action can no longer change what this repo's workflows run.

- Fix: every workflow and action here names each action of another publisher by full commit SHA, with its exact tag in a comment.
- Test: requirement 0023.3 fails a workflow or action that uses another publisher's action by tag.
- Chore: no Dependabot config, since `no-schedule-triggers` forbids its timer; a bump moves the SHA and the tag comment together.
