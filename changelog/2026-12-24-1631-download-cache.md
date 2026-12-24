### 2026.12.24.1631

> A private runner downloads each Fitness version once, and a slow download no longer fails job after job.

- Fix: a self-hosted runner keeps the installer, engine and checks downloads in `~/.cache/fitness-downloads`, each for 7 days after its last use.
- Fix: each job checks a kept file against a hash from GitHub or the attested installer before every use. A mismatch downloads again.
- Fix: a self-hosted job installs its programs in its own temporary folder, so another job's files never run in it.
- Fix: a retried installer download opens a new connection on a self-hosted runner. Over HTTP/2, curl kept retrying on the slow one.
- Fix: a self-hosted runner's fourth try has no speed limit, only 210 seconds, so a slow line is slow and not red.
