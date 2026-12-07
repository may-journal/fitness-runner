<!-- cspell:ignore temurin sdkmanrc -->

# Run prebuilt Fitness in CI

Fitness builds its installer, runner, and checks when publishing a release. Consumers download executables; they do not compile Fitness or install Go. Selected project checks may still need the tools their language module runs.

The GitHub Actions example uses the `v1` major tag, which always points at the newest verified 1.x release. Download examples name `v1.2.0` and run all checks in external mode. [Install latest](#install-latest) follows the current published release.

## Download the Go installer

This setup is for Linux amd64, from any directory. It installs into a private directory under your home and verifies the executable before running it. It needs curl and shasum, plus Git for file checks.

```bash
mkdir -p "$HOME/.local/fitness"
cd "$HOME/.local/fitness"
curl -fsSL https://github.com/may-journal/fitness-runner/releases/download/v1.2.0/fitness-install-1.2.0-linux-amd64 -o fitness-install-1.2.0-linux-amd64
curl -fsSL https://github.com/may-journal/fitness-runner/releases/download/v1.2.0/checksums.txt -o checksums.txt
grep '  fitness-install-1.2.0-linux-amd64$' checksums.txt | shasum -a 256 -c -
chmod +x fitness-install-1.2.0-linux-amd64
```

For another host, replace `linux-amd64` in the asset URL, filename, and later commands with the matching platform below. These are release assets, not paths to files checked into Git.

| Host | Platform |
| --- | --- |
| Linux, Intel or AMD 64-bit | `linux-amd64` |
| Linux, ARM 64-bit | `linux-arm64` |
| macOS, Intel | `darwin-amd64` |
| macOS, Apple silicon | `darwin-arm64` |

## Install latest

This setup downloads the current published installer and verifies its checksum before installing it. It needs authenticated `gh` and `shasum`, with no Go compiler. Choose your platform from the table above; the example uses a Mac with Apple silicon.

The default destination is `$HOME/.local/share/fitness/fitness-install`. Set `FITNESS_INSTALL_DIR` before running the block to use another directory. The installer keeps a stable filename as releases change; the second command block runs it from the consumer repo root.

```sh
(
set -e
FITNESS_PLATFORM=darwin-arm64
FITNESS_RELEASE=$(gh release view --repo may-journal/fitness-runner --json tagName --jq .tagName)
FITNESS_INSTALL_DIR=${FITNESS_INSTALL_DIR:-"$HOME/.local/share/fitness"}
FITNESS_SETUP=$(mktemp -d)
cd "$FITNESS_SETUP"
gh release download "$FITNESS_RELEASE" --repo may-journal/fitness-runner --pattern "fitness-install-*-$FITNESS_PLATFORM" --pattern checksums.txt
grep "  fitness-install-.*-$FITNESS_PLATFORM$" checksums.txt | shasum -a 256 -c - && chmod +x fitness-install-*-"$FITNESS_PLATFORM" && mkdir -p "$FITNESS_INSTALL_DIR" && mv fitness-install-*-"$FITNESS_PLATFORM" "$FITNESS_INSTALL_DIR/fitness-install"
)
```

```sh
"${FITNESS_INSTALL_DIR:-$HOME/.local/share/fitness}/fitness-install" --version latest
```

Each invocation resolves the latest release online, verifies the bundle, and reuses its cache. Failed lookup or verification fails the command. Rerun setup to refresh the installer itself.

## Run checks

From the consumer repository root, run one command:

```bash
"$HOME/.local/fitness/fitness-install-1.2.0-linux-amd64" -- --policy=external --all
```

The Go executable fetches a pinned bundle, verifies hashes and archive paths, and caches the binaries. Failed downloads, installs, or checks return a failing exit code. No copied shell installer is involved.

## Install checks

The engine and the checks install separately, each at its own version. From release 1.66.0, `--with-checks` installs each check the repo pins in `checkVersions`, as [check versions](checks.md#check-versions) describes. The [installer guide](../../go/cmd/fitness-install/README.md#checks) says how pins resolve and verify.

```bash
"$HOME/.local/fitness/fitness-install-1.66.0-linux-amd64" --with-checks -- --policy=external --all
```

The same flag goes before `--install-hook`, and the action takes `with-checks: 'true'` once its `v1` tag reaches 1.66.0. `FITNESS_WITH_CHECKS=true` works like the flag. The shared hooks set it to `pinned`, which installs checks only where `checkVersions` is set. An older installer ignores it.

The engine holds no check but `local-branch`, so an install that fails offline fails the run. A pin with no matching release warns, and that check does not run.

## Repo policy

To use external mode in both hooks and CI, commit this `.fitnessrc.json` in the consumer repo:

```json
{
  "policy": "external"
}
```

Then invoke the installer without runner flags to run every check. Each check decides whether it applies; applicable project checks may need their own tools. Use `--checks=name,name` or a config `checks` list only to request a subset. CLI selection replaces the config list; empty, unknown, or duplicate names fail.

A full-suite run includes new checks after an upgrade; an explicit list stays fixed. External mode never infers policy from the Git remote or installs hooks by default. Local file checks need no GitHub token or source upload; remote checks and project tools keep their own prerequisites. The runner preserves existing org behavior when policy is omitted.

## Jenkins

Save this complete `Jenkinsfile` in the consumer repo and configure a Pipeline from SCM job. Its `linux` agent must be Linux amd64 with curl and shasum. The temporary workspace directory holds the downloaded executable; the check runs in the consumer checkout.

```groovy
pipeline {
  agent { label 'linux' }
  options { skipDefaultCheckout(true) }
  stages {
    stage('Checkout') {
      steps { checkout scm }
    }
    stage('Download Fitness') {
      steps {
        dir("${env.WORKSPACE}@tmp/fitness") {
          sh '''
            curl -fsSL https://github.com/may-journal/fitness-runner/releases/download/v1.2.0/fitness-install-1.2.0-linux-amd64 -o fitness-install-1.2.0-linux-amd64
            curl -fsSL https://github.com/may-journal/fitness-runner/releases/download/v1.2.0/checksums.txt -o checksums.txt
            grep '  fitness-install-1.2.0-linux-amd64$' checksums.txt | shasum -a 256 -c -
            chmod +x fitness-install-1.2.0-linux-amd64
          '''
        }
      }
    }
    stage('Fitness') {
      steps {
        sh '"$WORKSPACE@tmp/fitness/fitness-install-1.2.0-linux-amd64" -- --policy=external --all'
      }
    }
  }
}
```

The download stage only invokes standard tools. All installer logic runs in Go. Jenkins fails the check stage when Fitness returns a failure.

## GitHub Actions

Save as `.github/workflows/fitness.yml` in the consumer repo:

```yaml
name: Fitness
on: [push, pull_request]
permissions:
  contents: read
jobs:
  fitness:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: may-journal/fitness-runner@v1
        with:
          policy: external
```

The action downloads the native installer and checks its hash, then invokes it. Go handles action inputs, outputs, caching, and check execution. Use a full action commit SHA if your team requires a fixed source ref.

Findings fail the job with error annotations. A pull request checks its changed files first, then scans every file once they pass, as [pull request stages](checks.md#pull-request-stages) explains. A check that cannot run, such as one missing its tool, adds a `::notice` and a line in the job summary's Info section. Info never fails the job.

## Commit hook

After downloading the installer, run this once from the consumer repository root:

```bash
"$HOME/.local/fitness/fitness-install-1.2.0-linux-amd64" --install-hook -- --policy=external --all
```

This installs a compiled Go `pre-commit` executable and its check settings into Git's active hook directory. With no commit-msg hook, its `semantic-commit` judges the branch's earlier commits, so a bad subject fails the next commit. It refuses to replace existing hooks or their settings. No shell wrapper, Go toolchain, or automatic file fix is involved.

The hook checks working-tree files, not an isolated staged snapshot. A failed check blocks the commit; CI runs independently of local hooks. Teams with an existing hook manager can invoke the installer through that manager instead.

## Calling shared Go hooks

Hook managers can invoke the installer with `-- hook pre-commit` or `-- hook commit-msg` followed by the message file. The installer puts verified bundle tools on the child process PATH while preserving project tools.

## Cache and versions

`--install-only` prints the binary directory as its last line without running checks; with `--with-checks`, a line before it names the installed checks folder. Save that path and invoke its `fitness` executable for offline use. `fitness prefetch` downloads every check the repo pins, for a CI cache or offline use. Offline, the installer runs its cached bundle, and the engine matches against the last cached release index, however old.

The cache defaults to `$XDG_CACHE_HOME/fitness` or `$HOME/.cache/fitness`; `FITNESS_CACHE_DIR` chooses another private path. Go verifies archived and installed files before reuse. Repairs switch to a new copy without removing files used by running checks. Once a day, a run deletes releases unused for 30 days or superseded, never the running engine, its checks or an exact pin.

Upgrade or roll back with `--version VERSION`; `--version latest` is explicit opt-in. The action's `version` input follows the same rules. An exact action tag loads its installer; a major tag such as `v1` loads its newest release, and other refs load the latest.

## Network waits

Each network read first prints the host it asks and how long it waits. The latest release lookup and the hash manifest give up after five seconds. A failed lookup falls back to the recorded or newest installed version with one warning. The bundle download waits up to two minutes and prints its size before it starts, because it has no fallback.

The runner, `gh` and git reach the network through `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY`, and git also reads its `http.proxy` setting. A run with `local-branch`, `dependency-currency` beside a root `package.json`, or a commit message linking an Issue first probes the GitHub API host. The host is `GITHUB_API_URL` when set, else `api.github.com`, or `GH_HOST` for GitHub Enterprise Server. The probe connects once, through the proxy, within two seconds.

When the probe fails, those checks, `workflow-ref-exists` and the pre-push gate report info naming the host and proxy, without connecting. `issue-link-once` skips its open PR read and still judges the branch commits. Uncached checks requiring `github` or `network` are skipped as offline, and Go checks run with `GOPROXY=off`, failing at once on a missing module. A plain commit probes nothing, and when the probe passes, a slow registry or proxy still ends at the 60s fast total.

## Performance record

`fitness --json=<file>` also writes the run as JSON: its `start`, `elapsedMs` and `runnerBytes`, and each check's cost, span and `cpuMs`. A file it cannot write fails the run. In GitHub Actions, the job summary adds a check timing table with each check's stage, slowest first. `fitness perf <file>` prints the same times from a kept record.

The shared CI writes this file and the Binary distribution smoke job adds `fitness-release record`. That command prints each release asset's size and the time to install from an empty cache. Release builds run the same job, so each release gets a record per Linux platform.

History is the trail of `fitness-performance-*` workflow artifacts, kept 90 days. Compare runs by downloading them with `gh run download`. A dashboard such as studio-pulse could read the same artifacts later, read-only; nothing in Fitness writes history elsewhere.

## Speed gate

Every run judges afresh. A check fails the run when its result says `reused` or `cached`, or has a verdict but no `start` and `end`. `fitness perf` refuses such a record, and a local command run past `runBudgetMs` fails, while CI only records `runMs`; see [config](../../go/docs/config.md).

The `speed` job of `ci.yml` runs main's `fitness` and each pull request's over every file by turns, `perfRuns` times each. It saves every `--json` report in the `fitness-speed` artifact. The `perf-vs-main` check from fitness-checks then compares the medians, posts the table and fails a check slower than main. Nobody types timing numbers into a pull request.

## Box diagram

`fitness boxes <report.json> <page.html>` draws a `--json` report as one HTML page. The shared CI writes it as `fitness.html` beside `fitness.json`, so each `fitness-performance-*` artifact holds both. To open it, download the artifact from the run's Summary page, or run `gh run download <run-id> --pattern 'fitness-performance-*'`. Then open `fitness.html` in any browser; it needs no network.

Each box is one check, and its area is that check's share of the chosen measure: runtime, binary size, or error lines. A check may print several lines for one problem, so the last counts lines. A green edge means passed and a red edge failed or timed out, and the box says so in words.

Checks with nothing to measure, such as no error lines, sit in a row of equal small boxes below. Hover or focus a box for its numbers, or open the table under the diagram for every value.

## Actions minutes

GitHub bills each job in a private repo rounded up to a whole minute, so job count drives the bill. `fitness-release minutes` totals it from the runs and jobs API:

```sh
go -C go run ./cmd/fitness-release minutes --org may-journal --days 4
```

It prints one Markdown row per workflow: jobs that ran, billed minutes, and the median job's seconds. A skipped job started no runner, so it counts neither. `--repos owner/a,owner/b` names repos instead of an org's private ones. GitHub lists at most 1,000 runs per repo for one window, so keep `--days` short on a busy repo.

## What stays

Three changes looked cheaper and were measured instead. None changes a whole-minute bill, so each stays as it is.

| Kept | Measured | Why it stays |
| --- | --- | --- |
| No cancel-in-progress on the suite | a cancelled 20 s suite job still bills one minute | cancelling a superseded push saves no minute |
| Full-history checkout | 1–3 s of a 20–60 s job | changelog-updated, semantic-commit and plan-trailer read the branch's commits |
| One process per check | a 62-check run took 1,681 ms, the same as its slowest check | the pool starts every check in parallel, so startup adds no measurable time |

## Reusable workflows

Every may-journal repo runs the same checks by calling reusable workflows, which keeps repos current as checks grow. fitness-runner publishes [ci-reusable.yml](../../.github/workflows/ci-reusable.yml), [pr-check-reusable.yml](../../.github/workflows/pr-check-reusable.yml), [issue-check-reusable.yml](../../.github/workflows/issue-check-reusable.yml), [close-check-reusable.yml](../../.github/workflows/close-check-reusable.yml), [dupe-check-reusable.yml](../../.github/workflows/dupe-check-reusable.yml), and [comment-check-reusable.yml](../../.github/workflows/comment-check-reusable.yml). Each runs one `fitness` step from a pinned binary release, so consumers need no Go toolchain, as the [downloads above](#download-the-go-installer) show. An explicit `ref` keeps the source-build path with `GOPROXY=direct`.

`.github/workflows/pr-check.yml`:

```yaml
name: PR check
on:
  pull_request:
    types: [opened, edited, reopened, synchronize]
  workflow_dispatch:
jobs:
  pr-check:
    uses: may-journal/fitness-runner/.github/workflows/pr-check-reusable.yml@v1
    permissions:
      contents: read
      pull-requests: read
      issues: read
```

`.github/workflows/issue-check.yml`:

```yaml
name: Issue check
on:
  issues:
    types: [opened, edited, reopened, labeled]
  workflow_dispatch:
jobs:
  issue-check:
    uses: may-journal/fitness-runner/.github/workflows/issue-check-reusable.yml@v1
    permissions:
      contents: read
      issues: write
```

## Issue kinds

Each `.github/ISSUE_TEMPLATE/*.md` is an issue kind, keyed by its `labels` front matter. [issue-check](../../.github/workflows/README.md#issue-check) judges a labeled Issue by its template's sections and pitch, so a new kind is one template file. Plan and Epic add their own checks, and an Issue with no kind label passes. The older `plan-check-reusable.yml` still judges Plans only, for repos that call it.

## Closing issues

may-journal/.github syncs this [close-check](../../.github/workflows/README.md#close-check) caller into each repo:

```yaml
name: Close check
on:
  issues:
    types: [closed]
jobs:
  close-check:
    uses: may-journal/fitness-runner/.github/workflows/close-check-reusable.yml@v1
    permissions:
      contents: read
      issues: write
      pull-requests: read
```

It reopens issues closed with unchecked items; `fitness pr-check` fails PRs closing one.

## Comments

may-journal/.github syncs this [comment-check](../../.github/workflows/README.md#comment-check) caller into each repo. It judges every author but the known bots `fitness comment-check` lists, and carries no list of its own. A submitted review is judged in one job, so a review with ten comments bills one minute:

```yaml
name: Comment check
on:
  issue_comment:
    types: [created, edited]
  pull_request_review:
    types: [submitted]
  pull_request_review_comment:
    types: [edited]
  workflow_dispatch:
jobs:
  comment-check:
    uses: may-journal/fitness-runner/.github/workflows/comment-check-reusable.yml@v1
    permissions:
      contents: read
      issues: write
      pull-requests: write
```

Agents run `fitness comment-check --blob -` on a draft before posting, so a failing reply should be rare. In Claude Code, [the fitness skill's hooks](../../skills/fitness/SKILL.md#hooks-in-claude-code) run that check before each `gh` post.

## Duplicate issues

The issue-check caller above also runs [dupe-check](../../.github/workflows/README.md#dupe-check) in its one job, so a repo needs no dupe-check caller. A manual issue-check run also prints every pair's score, so a repo can tune its `dupeCheck` scores before turning the close tier on. `dupe-check-reusable.yml` stays for older callers and answers only a manual run.

## Reusable CI

Node repos get Node from `.nvmrc` and `npm ci` from the lockfile. Java repos get the JDK a root `.java-version`, `.sdkmanrc` or `.tool-versions` pins through `actions/setup-java`, from the vendor `java-distribution` names, `temurin` by default. SwiftLint is pinned by `swiftlint-version`; bump it with laptops.

`.github/workflows/ci.yml` (a Swift repo passes `swift: true`, which installs the pinned SwiftLint):

```yaml
name: CI
on:
  push:
    branches: [main]
  pull_request:
  workflow_dispatch:
jobs:
  fitness:
    uses: may-journal/fitness-runner/.github/workflows/ci-reusable.yml@v1
    with:
      swift: true
```

A pull request checks only the files it changes, and the push to `main` after merge checks every file. An org ruleset already runs this suite in every repo, so most repos need no caller.

## Per-repo pieces

Run `fitness init` to install the shared git hooks and point `core.hooksPath` at them. A repo runs every check, since each check skips itself when its language, tool, or config is absent. Go repos get `go vet`, `go test`, and `gofmt` this way. A `.fitnessrc.json` names only exceptions:

```json
{
  "planApprovers": ["your-login"]
}
```

Repo-specific build or tests go in an executable `.githooks/pre-commit.local`. A push runs `.githooks/pre-push.local` the same way, on the checked-out tree, except when it only deletes branches. Past the 450s test total its process group is stopped and the commit or push is refused. The hooks also give each git call they make ten seconds.

## Org-wide

An org ruleset runs `fitness-suite.yml` from the `v1` tag in every repo with no caller file. Its one job runs the suite and `fitness pr-check`, so the org needs no separate pr-check ruleset. `pr-check-reusable.yml` stays for a repo that wants pr-check alone. The org `.github` repo supplies the Plan issue template and conventions by default.

The org's `auto-merge.yml` runs as a ruleset workflow too, acting as the `may-journal-automation` App. It reads the org secrets `AUTOMATION_APP_ID` and `AUTOMATION_APP_KEY`.

A draft marked ready or an approval never starts it, so may-journal/.github syncs this caller into each repo as `.github/workflows/auto-merge-on-ready.yml`:

```yaml
name: Auto-merge on ready
on:
  pull_request_target:
    types: [ready_for_review]
  pull_request_review:
    types: [submitted]
permissions:
  contents: read
jobs:
  auto-merge:
    if: github.event_name != 'pull_request_review' || (github.event.review.state == 'approved' && github.event.pull_request.head.repo.full_name == github.repository)
    uses: may-journal/fitness-runner/.github/workflows/auto-merge.yml@v1
    secrets: inherit
```
