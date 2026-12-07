### 2026.12.07.2130

> Checks can judge an agent's Bash commands and an issue's title, while the runner only routes them.

- Feat: the Claude hook gives each Bash command to the checks whose `files` pattern declares `.fitness/targets/bash-command.json`.
- Feat: issue-check gives each issue's title and labels to the checks that declare `.fitness/targets/issue.json`.
- Feat: issue-check judges a title-only edit, and fails an unlabeled issue when a target check finds something.
- Fix: an issue whose findings change with no body change gets a fresh verdict comment.
