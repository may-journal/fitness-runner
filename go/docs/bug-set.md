# bug-set

`sh scripts/bug-set.sh` keeps a set of a repo's past bugs in `bugs/bug-set.json` and scores a fitness build against it in `bugs/bug-score.json`.

Each bug pairs a merged fix or revert PR with the PR that caused it. The score names the checks that would have failed on each causing PR. So every release can show how many real past bugs its checks stop.

## Any repo

Any repo with 20 or more fix and revert PRs on its main branch gets its own set. `sh scripts/bug-set.sh qualify --repo=<owner/name>` counts them in a clone that holds no file contents, and fails below 20. `--root=<clone>` counts in a local clone instead.

Run the script from a fitness-runner checkout with `--root` at a clone of the repo. Build the set, verify each candidate, then commit `bugs/bug-set.json` in that repo, so a private repo's bugs stay private. The script refuses a `--set` or `--out` outside `--root`.

Refresh a set by running `build` again after new fixes merge, then verifying only the new candidates. Score each release into the repo's own `bugs/bug-score.json`. `sh scripts/bug-set.sh rollup <score files>` sums the scores per check without naming a repo, PR or commit, for a public report.

## Build and verify

`sh scripts/bug-set.sh build --root=<repo>` reads the first-parent history of `origin/main`, else of `HEAD`; `--ref` names another branch. A fix is a squash merge whose title starts `fix:`, `fix(scope):`, `revert:` or `Revert "` and ends `(#N)`. A revert's cause is the commit it names. Any other fix's cause is the PR that last touched most of the code lines the fix changed, by `git blame`.

The blame leaves out tests, test data, changelogs, Markdown, text and lock files. A fix with no causing PR is dropped. `build` writes each new pair as a candidate. It keeps every pair a person already verified or dropped, so a rerun adds only new fixes.

A person checks each candidate once, reading both PRs. `sh scripts/bug-set.sh mark --root=<repo>` reads one verdict per stdin line, in four fields split by tabs. They are the fix's PR number, `verified` or `dropped`, a different causing commit the person found or nothing, and a short note.

## The set

`bugs/bug-set.json` is one object: `version`, the format's version, now 1, and `bugs`, the pairs, newest fix first. Each pair has:

| Field         | Meaning                                                                                   |
| ------------- | ----------------------------------------------------------------------------------------- |
| `fix`         | The fix or revert PR's number.                                                            |
| `fixCommit`   | Its squash commit on the branch.                                                          |
| `kind`        | `fix` or `revert`.                                                                        |
| `cause`       | The causing PR's number; absent when none was found.                                      |
| `causeCommit` | The causing PR's squash commit.                                                           |
| `blamedLines` | How many of the fix's blamed lines the cause last touched; absent when a person chose it. |
| `status`      | `candidate`, `verified` or `dropped`.                                                     |
| `note`        | Why a person verified or dropped the pair.                                                |

## Score

`sh scripts/bug-set.sh score --root=<repo> --fitness=<binary> --label=<version>` scores each verified pair in a detached work tree. It runs `fitness --format=json` on the files the causing PR added or changed, at the cause and at its parent. A check caught the bug when it fails at the cause but passes at its parent. When the cause only added files, the parent has none to judge, so every check that fails at the cause counts.

Then it writes the fix's version of each test file it changed into the cause and runs them. Go tests run with `go test`: the tests the fix added or changed in each folder, else the whole package. `--test=<command>` runs a shell command in the tree instead, with the test files in `FIX_TEST_FILES`, one per line.

Arguments after `--` go to fitness. Tests that fail at the cause run at the fix too. Each run stops after `--timeout`, 10 minutes unless set, and `--jobs` pairs, 4 unless set, score at once. An interrupt removes the work trees and writes no score.

## The score file

`bugs/bug-score.json`, or the file `--out` names, is one JSON object. Each entry of its arrays sits on a line of its own, so a diff shows one line per changed check or pair:

| Field         | Meaning                                                                       |
| ------------- | ----------------------------------------------------------------------------- |
| `version`     | The format's version, now 1.                                                  |
| `fitness`     | `--label`, else `sha256:` and the start of the fitness binary's hash.         |
| `generated`   | When the score ran, in UTC.                                                   |
| `bugs`        | How many verified pairs it scored.                                            |
| `caught`      | How many of them at least one check caught.                                   |
| `testsCaught` | How many of them the fix's own tests caught, with `fixTests` of `fail`.       |
| `notScored`   | How many pairs fitness, git or a test could not run on; each result says why. |
| `checks`      | One entry per check that ran on any cause, most caught first, then by name.   |
| `results`     | One entry per verified pair, in the set's order.                              |

## Check scores

Each `checks` entry is one check's score:

| Field    | Meaning                                                              |
| -------- | -------------------------------------------------------------------- |
| `check`  | The check's name.                                                    |
| `caught` | How many bugs it caught.                                             |
| `failed` | How many causing PRs it failed on, including failures already there. |
| `fixes`  | The fix PR numbers of the bugs it caught.                            |

## Pair scores

Each `results` entry is one pair's score:

| Field      | Meaning                                                                                                                                 |
| ---------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `fix`      | The fix PR's number.                                                                                                                    |
| `cause`    | The causing PR's number.                                                                                                                |
| `failed`   | The checks that failed at the cause.                                                                                                    |
| `caught`   | Those of them that passed at the cause's parent.                                                                                        |
| `fixTests` | What the fix's own tests did at the cause, as listed next.                                                                              |
| `error`    | The last line fitness, git or a test printed when the pair could not be scored, which leaves its other results empty; absent otherwise. |

`fixTests` is one of these:

| Value         | Meaning                                                 |
| ------------- | ------------------------------------------------------- |
| `none`        | The fix changed no test file.                           |
| `skipped`     | Its tests are not Go and no `--test` command was given. |
| `pass`        | They pass at the cause, so they miss the bug there.     |
| `fail`        | They fail at the cause and pass at the fix.             |
| `broken`      | They fail at the cause and at the fix too.              |
| `build-error` | They do not build at the cause or at the fix.           |
| `timeout`     | They ran past `--timeout` at the cause or at the fix.   |

## Rollup

`rollup` prints one JSON object summed over the score files it names. It refuses files of another version, or of more than one fitness build:

| Field     | Meaning                                                              |
| --------- | -------------------------------------------------------------------- |
| `version` | The format's version, now 1.                                         |
| `fitness` | The fitness build every score file scored.                           |
| `sets`    | How many score files it summed.                                      |
| `bugs`    | Their `bugs`, summed; `caught`, `testsCaught` and `notScored` too.   |
| `checks`  | One entry per check in any of them, most caught first, then by name. |

Each `checks` entry holds the check's name in `check`, and in `sets` how many score files ran it. Its `caught` and `failed` are summed over those files.
