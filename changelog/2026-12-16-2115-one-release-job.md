### 2026.12.16.2115

> One release job publishes, verifies the download and promotes, with no Go and no build.

- Feat: `release.yml` is one job that unpacks `fitness-ci` from the tested bundle and sets up no Go.
- Feat: `fitness-release verify-published` downloads each asset back, retrying a 5xx, a drop or a 30 s stall, and matches each hash.
- Feat: `fitness-ci record-step-times` writes each step's seconds into the job summary, since the limit is not yet timed.
- Test: 0016.6 and 0016.7 stop the promotion on a bad hash, time the steps and retry a flaky download.
- Docs: requirements 0016.6 and 0016.7 on a 5xx or a drop, with no fork's copy published, and the release job in `fitness-release`.
