### 2026.12.21.2300

> Help text now lives in one place: the doc comment of the setting or command it describes.

- Feat: `fitness docs`, `explain` and `llms` print doc comments, read from the Go files the binary embeds; `hook-cost` is a new topic.
- Feat: the `generated` check fails a new Markdown page in `go/docs`.
- Fix: every Markdown page in `go/docs` is gone, with the `coverage` and `languages` topics, whose text `go doc` prints.
- Fix: the release writes `llms.txt` with the fitness it publishes.
- Test: requirement 0003.7 matches each topic with its comment and each config key, and adds Markdown pages to a checkout.
