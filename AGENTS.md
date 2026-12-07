# Agents

Guidance for AI agents working in this repository.

## Plans are Issues

Plans live as GitHub Issues under the `Plan` label, not as files in the repo. Each plan Issue follows the [Plan template](.github/ISSUE_TEMPLATE/plan.md): a one-line pitch, a `## Background`, and a `## What needs to happen` checklist.

A plan names the bug or feature it solves with a GitHub closing keyword (`Fixes #NN`) in its body. So the PR that closes the plan is required to close that issue too.

## Approval gate

An agent may work an Issue as it sees fit: implement it, branch, commit, and push. This is allowed once an allowed approver comments approve in any form, typos allowed, unless negated, as in "not approved". The `planApprovers` key in `.fitnessrc.json` lists the approvers; unset, the repo's owner and org members may approve. Until such a comment exists, do not start the work; refine the Issue description instead, then wait for approval.

Agents can't approve their own Plans. The gate never counts an approval by a bot or by the account pushing, so the owner must approve.

## Once approved

Follow the repo's normal flow. Commit straight to `main`, run the full `fitness` suite before committing, and pair each change with an [entry file](https://github.com/may-journal/fitness-checks/blob/main/cmd/fitness-check-changelog/README.md#entry-files). A pull request adds one `changelog/<yyyy-mm-dd-HHMM>-<change>.md` in its first commit, and later commits edit its bullets, which release notes list. The PR description's `## Changelog` links that file, as the [PR template](.github/PULL_REQUEST_TEMPLATE.md) shows, and never copies its bullets.

A commit message never names an issue or PR. The PR body closes the approved Plan instead, as `Closes #NN`, or `Closes <owner>/<repo>#NN` for another repo's Plan.

The `pre-push` hook blocks a push whose branch has an open PR that closes no approved Plan Issue. A branch with no open PR yet pushes through, and its PR check gates the Plan. Chore and docs-only pushes are exempt. A PR body names the agent that wrote it, such as `Agent: Claude`, so a reviewer knows whom to ask.

## Ask in chat

Ask the owner each open question in chat, where he answers, never in a PR or issue body, doc or page. The [open-questions check](https://github.com/may-journal/fitness-checks/blob/main/cmd/fitness-check-open-questions/README.md) fails a list of them anywhere else.

## Working with checks

`fitness llms` explains the whole CLI and `fitness explain <check>` explains one check. Read the checks in [fitness-checks](https://github.com/may-journal/fitness-checks), each with a README, and the engine and shared logic in `go/pkg/` and `go/internal/` here before changing code. Fix what a check finds. Never pass `--no-verify` to git, and never set an environment variable to skip a check.
