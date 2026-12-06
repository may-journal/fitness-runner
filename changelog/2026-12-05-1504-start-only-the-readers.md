### 2026.12.05.1504

> One edited file starts only the checks that read it, and the Claude Code edit hook answers sooner.

- Perf: a reused pass is keyed on its check's files' content, each shared pattern matched once, so an edit starts only readers.
- Perf: the edit hook runs checks in its own process, and a run builds each module's local checks with one go command.
- Feat: a local Go check's `Files` names the files it reads, and the repo's own checks use it.
- Fix: a changed executable bit or an edit git assumes unchanged starts a check's readers, and an empty post body stays a body.
- Test: 0003.3 proves an edit starts exactly its readers, and `scripts/bench-runs.sh` compares two builds with hyperfine.
