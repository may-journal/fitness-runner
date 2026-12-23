### 2026.12.23.2115

> Release notes list every change a release ships, even when the tag before it published nothing.

- Fix: `release-notes` starts the entries and the compare link from the newest earlier tag whose release is published, and skips a draft.
- Fix: `release-pr` lists its entry files and links its compare view from the same tag.
- Fix: both commands fail and say so when GitHub cannot list the releases, and `release-pr` now does in a shallow clone too.
- Docs: requirement 0008.4 says the notes list each entry since the last published release.
- Test: requirement 0008.4 writes the notes and the release PR with an empty draft between two releases.
