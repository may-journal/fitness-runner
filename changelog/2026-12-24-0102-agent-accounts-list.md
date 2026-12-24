### 2026.12.24.0102

> Several agent accounts share one rule, so no agent's comment lets another agent comment.

- Feat: the `agentAccounts` list replaces the `agentAccount` key of 1.98.0, which nothing reads now.
- Feat: no listed account ever counts as the person who spoke last on a PR.
- Feat: `fitness claude-hook` lets any listed account answer a person, and its refusal shows the list.
- Feat: a repo's list adds to the org policy's, and a bare login, a blank entry or a repeat stops the run.
- Test: requirement 0179 refuses a second agent's comment after a first agent's answer.
