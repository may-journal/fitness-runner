### 2026.12.17.0010

> Every CI run still downloads checks and their describe lines when GitHub is slow to answer a lookup.

- Fix: every GitHub Actions run downloads checks and describe lines after a lookup times out, as prefetch already did.
- Fix: this covers `fitness-install --with-checks`, the release job, a plain `fitness` run and on-demand fetches.
- Fix: hooks still skip the download, even inside a GitHub job.
- Test: 0016.8 installs every check and describe line in a CI job behind a silent proxy, and none from a CI hook.
- Docs: requirement 0016.8 covers CI filling its cache, where silence skips only its hooks' downloads.
