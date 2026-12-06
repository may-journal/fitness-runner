### 2026.12.05.1826

> The repo passes the newly released prose checks, and the text fitness prints has no em dash.

- Docs: the README, architecture, ADR and agent pages and the old changelog use commas, colons and full stops for dashes.
- Fix: `fitness --help` opens with a colon, and the job summary joins its totals with a middle dot.
- Fix: the job summary shows `-` for a crashed check's files, as the terminal does.
- Test: requirement 0003.7 says `--help`, `llms`, `docs` and `list`, which explain each command and page, print no em dash.
- Docs: the action descriptions and the Java, lockfile and source data files split their long sentences for `prose-budget`.
