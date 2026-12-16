### 2026.12.16.1634

> A run that can't reach GitHub uses the check release index embedded in its runner release.

- Feat: `build-release-bundle` reads the release index into `go/internal/distribution/embedded/index.json` before GoReleaser runs; a tag build stops without it; a snapshot embeds none.
- Feat: the runner embeds that index with `go:embed`; a source build embeds only the placeholder beside it.
- Fix: with no index cached, an unanswered read falls back to the embedded index; offline, a major takes its newest cached release.
- Test: 0002.6 runs restored checks from a fresh cache while GitHub is silent; 0002.1 lists pins with a source build.
- Test: 0008.7 embeds the index a branch build reads and stops a tag build whose index read fails.
