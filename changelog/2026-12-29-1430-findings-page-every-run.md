### 2026.12.29.1430

> Every pull request that Fitness judges has a findings page to open.

- Feat: a clean run publishes its HTML findings page too, with each check and its result.
- Fix: a finding that names no file is listed in words on the page, where the run used to draw nothing.
- Fix: the performance record keeps each failed check's findings, so a page lists them even when drawing it failed.
- Fix: a job that fails with nothing to draw publishes a page that says so and links the run.
