<!-- cspell:ignore goreleaser -->


# Distribution

Consumers install source with `go install` or download verified static binaries from GitHub Releases. Each bundle holds one `fitness` binary, the runner and `local-branch`, and each other check ships from fitness-checks, as [the split ADR](https://github.com/may-journal/fitness-runner/issues/1015) decides. The installer links `fitness-check-local-branch` to it, so a script that calls that check by name keeps working.

That bundle is 14 MB unpacked in a 6 MB archive, down from 219 MB and 97 MB. Its download takes about 0.7 s, down from 1.4 to 3.2 s, measured on an M5 Max for #468.

## Versioning

Release Please owns semantic versions in `version.txt`, starting at `1.0.0`. Root tags such as `v1.0.0` identify binary releases. After verification, a `go/v1.0.0` alias points at the same commit for the module in `go/`. Go consumers pin the major with `@v1`, the newest v1.x.y; version 2 would require a module path migration to `/v2`.

Existing `go/v0.date.time` tags and their asset URLs remain valid. The installer and root action select legacy URLs for version 0 and root release tags for version 1. Entry files under `changelog/` record development changes and never set release versions.

Workflow callers and the action pin the major tag, `@v1`, and get each verified 1.x release with no update PR. A new major version needs a one-line change to `@v2`.

## Build and release gates

GoReleaser OSS 2.18.2 owns builds, archives, checksums, and publication. The [bundle config](../../.goreleaser-bundles.yml) builds the one `fitness` binary first. The [tools config](../../.goreleaser-tools.yml) then builds installers with those bundle hashes embedded. Pull requests use snapshots and test all four platforms on native hosts without Go on the consumer PATH.

## Release automation

After main CI passes, Release Please groups conventional commits in a release PR and owns its version. Once merged, it creates a draft release and an explicit root `v` tag. `fitness-release release-pr` links each new [entry file](https://github.com/may-journal/fitness-checks/blob/main/cmd/fitness-check-changelog/README.md#entry-files) and the compare view at the PR's head commit, and commits nothing. While the release is a draft, `fitness-release release-notes` writes its description from the entry files added since the previous tag.

The release workflow repeats native checks on four platforms, then the [publish config](../../.goreleaser-publish.yml) adds assets to that draft and publishes a prerelease. Passing installer and action checks promote it to latest and add its `go/v` module tag. When that release is the newest, the workflow moves its major tag, such as `v1`, to the same commit. A verified release also gains a PR that bumps this repo's own pins, in `chore` commits Release Please ignores.

The workflow uses `AUTOMATION_APP_ID` and `AUTOMATION_APP_KEY`. Install that App with write access to Contents, Pull requests, Issues, and Workflows. Its token lets tags and PR events start workflows without a manual trigger. Release PRs retain normal review, checks, and existing auto-merge rules.

## Retry a release

For a failed Release Please job, fix the cause and rerun the CI job. For a failed build or public check, rerun the failed jobs in the Release workflow. Each version keeps its existing tag and release.

GoReleaser can replace incomplete assets only while the release is a draft. Once public, the workflow skips publication and reruns verification.
