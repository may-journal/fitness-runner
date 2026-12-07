### 2026.12.07.2006

> The repo keeps Markdown only for its architecture and requirements.

- Docs: the pages on checks, local checks, CI, distribution and development move under `docs/architecture`, merged where they repeated each other.
- Docs: the prose study, the competition table and the Wardley maps move to Research issues.
- Docs: `AGENTS.md` goes; checks and hooks enforce its rules, and two that lack a check wait on new checks.
- Fix: the generator writes the engine's check list into `docs/architecture/checks.md`.
- Chore: `.fitnessrc.json` allows `skills/*/SKILL.md` and `version.txt` in `markdownAllowlist`, since code reads both.
