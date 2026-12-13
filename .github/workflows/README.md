<!-- cspell:ignore temurin sdkmanrc -->

# Workflows

GitHub Actions workflows for this repo.

## Reusable workflows

Every may-journal repo runs the same checks by calling reusable workflows, which keeps repos current as checks grow. fitness-runner publishes [ci-reusable.yml](ci-reusable.yml), [pr-check-reusable.yml](pr-check-reusable.yml), [issue-check-reusable.yml](issue-check-reusable.yml), [close-check-reusable.yml](close-check-reusable.yml), [dupe-check-reusable.yml](dupe-check-reusable.yml), and [comment-check-reusable.yml](comment-check-reusable.yml). Each runs one `fitness` step from a pinned binary release, so consumers need no Go toolchain, as the [installer downloads](../../go/cmd/fitness-install/README.md#download-the-go-installer) show. An explicit `ref` keeps the source-build path with `GOPROXY=direct`.

`.github/workflows/pr-check.yml`:

```yaml
name: PR check
on:
  pull_request:
    types: [opened, edited, reopened, synchronize]
  workflow_dispatch:
jobs:
  pr-check:
    uses: may-journal/fitness-runner/.github/workflows/pr-check-reusable.yml@v1
    permissions:
      contents: read
      pull-requests: read
      issues: read
```

`.github/workflows/issue-check.yml`:

```yaml
name: Issue check
on:
  issues:
    types: [opened, edited, reopened, labeled]
  workflow_dispatch:
jobs:
  issue-check:
    uses: may-journal/fitness-runner/.github/workflows/issue-check-reusable.yml@v1
    permissions:
      contents: read
      issues: write
```

## Org-wide

An org ruleset runs [fitness-suite.yml](#fitness-suite) from the `v1` tag in every repo with no caller file. So the org needs no separate pr-check ruleset. `pr-check-reusable.yml` stays for a repo that wants pr-check alone. The org `.github` repo supplies the Plan issue template and conventions by default.

The org's [auto-merge.yml](#auto-merge) runs as a ruleset workflow too, reading the org secrets `AUTOMATION_APP_ID` and `AUTOMATION_APP_KEY`. A draft marked ready or an approval never starts it, so may-journal/.github syncs this caller into each repo as `.github/workflows/auto-merge-on-ready.yml`:

```yaml
name: Auto-merge on ready
on:
  pull_request_target:
    types: [ready_for_review]
  pull_request_review:
    types: [submitted]
permissions:
  contents: read
jobs:
  auto-merge:
    if: github.event_name != 'pull_request_review' || (github.event.review.state == 'approved' && github.event.pull_request.head.repo.full_name == github.repository)
    uses: may-journal/fitness-runner/.github/workflows/auto-merge.yml@v1
    secrets: inherit
```
