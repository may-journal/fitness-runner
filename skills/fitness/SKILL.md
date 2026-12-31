---
name: fitness
description: Fix any failing fitness check by reading its own docs. Use when a check fails or you need to know what a check requires.
hooks:
  PostToolUse:
    - matcher: "Edit|Write|MultiEdit|NotebookEdit"
      hooks:
        - type: command
          command: fitness claude-hook
          timeout: 30
  PreToolUse:
    - matcher: "Bash|Artifact|mcp__.*"
      hooks:
        - type: command
          command: fitness claude-hook
          timeout: 30
  Stop:
    - hooks:
        - type: command
          command: fitness claude-hook
          timeout: 540
  SubagentStop:
    - hooks:
        - type: command
          command: fitness claude-hook
          timeout: 300
  SessionStart:
    - hooks:
        - type: command
          command: fitness claude-hook
          timeout: 30
  SessionEnd:
    - hooks:
        - type: command
          command: fitness claude-hook
          timeout: 30
---

# Fix a failing fitness check

Every check keeps its truth in docs that already exist. Read them in this order, and do not guess from the error alone.

## Read the failure

The error names the check, such as `doc-template`. `fitness list` names every check this repo runs.

## Read the check

Open `cmd/fitness-check-<name>/README.md` in the `may-journal/fitness-checks` repo. It states the rule, the exact errors and how a pass looks.

A repo's own check lives in its `fitness/<name>/` folder instead, with its README beside its Go source. To add one, write it in Go on the check SDK with unit tests, as the [local checks guide](../../go/check/check.go) shows. `fitness share` then offers it to every repo, once a person says yes.

## Read the requirements

Open [docs/requirements](../../docs/requirements) and search for the check name. Each requirement is proven by a test that runs the real product. The engine's own rules are there too, such as [engine front matter](../../docs/requirements/0001-engine-install-and-update-fitness.md).

## Read the architecture

Open [docs/architecture](../../docs/architecture) for where the check sits. [The components view](../../docs/architecture/03-components.md) shows its parts, and [the check protocol](../../go/pkg/checkkit/doc.go) explains how checks report.

## Fix and rerun

Fix the code or doc the error points at, never the check. Run `fitness <name>` from the repo root. Exit 0 means it passes.

## Hooks in Claude Code

`fitness claude-hook` judges Claude's work as it goes and hands any findings back to fix in the same turn:

- After an edit tool writes a file, it runs the file checks on that one file.
- Only the fast checks run there. The test stage, with tests, vet and build linters, waits for the stop.
- Before a `gh` call posts a body, even through `gh api`, GraphQL or a close, it judges it as `fitness --blob` does.
- A red body denies the call: create, edit, comment or review.
- When Claude stops, it runs every file and git check on the uncommitted files, and blocks once per turn when red.
- When a subagent stops, it runs those within four minutes on the files that subagent edited, and blocks each subagent once.
- When a feature branch's session starts, resumes, clears or compacts, it adds findings on the branch's changed files within 15 seconds.
- Each judged event and each session's end log what fitness cost to `claude-hooks.jsonl`; `fitness docs hook-log` has every field.

Commit and push stay with the git hooks. A repo with no `.fitnessrc.json` and no fitness git hooks passes silently.

This skill's front matter declares the hooks for the session that uses it. `fitness-install --claude-settings ~/.claude/settings.json` adds them to every session, run by the installed fitness; the next commit after an upgrade moves them to the new release. Requirements [0001](../../docs/requirements/0001-engine-install-and-update-fitness.md), [0005](../../docs/requirements/0005-hooks-guard-commits-and-pushes.md) and [0006](../../docs/requirements/0006-github-judge-text-before-and-after-it-posts.md) state each rule.
