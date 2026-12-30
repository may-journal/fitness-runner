### 2026.12.30.0405

> Anyone can read `fitness share` and know which checks they can share, and what to do next.

- Feat: `fitness share` lists a repo's own checks in plain English, under headings such as `Ready to share`.
- Feat: each check shows what it fails on, and a ready one shows the command that shares it.
- Feat: `fitness share --json` gives scripts every detail, with the scores and fixed paths the list leaves out.
- Feat: `fitness share --help` explains sharing with an example.
- Docs: the check guide shows how to rewrite a script in Go.
