### 2026.12.23.2343

> A PR's conversation holds only what people say and an agent's answers to them.

- Feat: `agentAccount` in `.fitnessrc.json` or the org policy names the account agents write as and turns this rule on; unset, it is off.
- Feat: `fitness claude-hook` blocks an agent's PR comment through `gh` unless a person commented or reviewed last, or when `gh` posts as another account.
- Feat: `comment-check` fails the same comments on GitHub by account.
- Fix: `comment-check` no longer matches how a status note opens, nor names one account in its code.
- Test: requirement 0179 covers a blocked comment, an answer, a second answer in a row and a wrong account.
