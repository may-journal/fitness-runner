# fitness-install

Installs a pinned release and runs Fitness without compiling consumer code. Release publishing embeds the version and the SHA-256 hashes of all four bundles. CI downloads and invokes the native executable directly.

Fitness builds its installer, runner, and checks when publishing a release. Consumers download executables; they do not compile Fitness or install Go. Selected project checks may still need the tools their language module runs.

The GitHub Actions example uses the `v1` major tag, which always points at the newest verified 1.x release. Download examples name `v1.2.0` and run all checks in external mode. [Install latest](#install-latest) follows the current published release.

## Usage

```bash
fitness-install -- markdown-filename-kebab-case --all
fitness-install --install-only
fitness-install --install-hook -- markdown-filename-kebab-case --all
fitness-install --version latest -- --help
```

Installer flags precede `--`; arguments after it reach Fitness unchanged. Install-only mode prints the directory holding the runner as its last line; with `--with-checks`, a line before it names the installed checks folder.

Built with `go install`, the installer defaults to the module version Go recorded, else latest. The runner replaces the installer process, so check exit codes and signals reach CI. `--install-hook` writes a compiled Go hook and saved options, preserving existing hooks.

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

The engine and the checks install separately, each at its own version. From release 1.66.0, `--with-checks` also installs each check the repo pins in `checkVersions`, as [check versions](../../../docs/architecture/03-components.md#check-versions) describes and `fitness check-versions` prints.

```bash
"$HOME/.local/fitness/fitness-install-1.66.0-linux-amd64" --with-checks -- --policy=external --all
```

The same flag goes before `--install-hook`, and the action's `with-checks: 'true'` input sets it for later steps too. `FITNESS_WITH_CHECKS=true` works like the flag. The shared hooks set it to `pinned`, which installs checks only where `checkVersions` is set. An older installer ignores it.

A suite run or a hook leaves the checks to the engine, unless it passes `--install-only` or `--no-builtins` or runs as the action. The engine fetches only the checks the run's files reach, as the release index fields of each version say. A full run fetches every pinned check, and a reached check that cannot be fetched is an info row naming it.

### Resolve and verify pins

Each pin resolves through the fitness-checks release index, or through its tags while no index is published. A tag or index answer is reused for 10 minutes. Each check archive must match its SHA-256 before its program is cached by release and platform. The installer hands the engine one folder of exactly the pinned checks as `FITNESS_CHECKS_DIR`.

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

Findings fail the job with error annotations. A pull request checks its changed files first, then scans every file once they pass, as [pull request stages](../../../docs/architecture/03-components.md#pull-request-stages) explains. A check that cannot run, such as one missing its tool, adds a `::notice` and a line in the job summary's Info section. Info never fails the job.

## Commit hook

After downloading the installer, run this once from the consumer repository root:

```bash
"$HOME/.local/fitness/fitness-install-1.2.0-linux-amd64" --install-hook -- --policy=external --all
```

This installs a compiled Go `pre-commit` executable and its check settings into Git's active hook directory. With no commit-msg hook, its `semantic-commit` judges the branch's earlier commits, so a bad subject fails the next commit. It refuses to replace existing hooks or their settings. No shell wrapper, Go toolchain, or automatic file fix is involved.

The hook checks working-tree files, not an isolated staged snapshot. A failed check blocks the commit; CI runs independently of local hooks. Teams with an existing hook manager can invoke the installer through that manager instead.

## Calling shared Go hooks

Hook managers can invoke the installer with `-- hook pre-commit` or `-- hook commit-msg` followed by the message file. The installer puts verified bundle tools on the child process PATH while preserving project tools.

## Latest release

`--version latest` asks the GitHub releases API for the newest release. The lookup sends `GH_TOKEN`, else `GITHUB_TOKEN`, else the token `gh auth token` prints. It then counts against that account's limit, not the one shared by every caller on an address. `GITHUB_API_URL` moves the API root, as GitHub jobs set it.

The answer is recorded in the cache as `latest-release.json`, and for 10 minutes later runs use it without a lookup. A failed lookup, such as HTTP 403 on a rate limit, prints one warning. The installer then uses the recorded answer or the newest installed version, and fails only with neither.

An exact `--version`, as the root action passes, never looks up.

## Cache and versions

Downloads and archive paths are checked in Go. Each cached copy has a version, platform, and hash key. A repair publishes a new copy and atomically switches the current pointer; older copies remain available to running checks.

Set `FITNESS_CACHE_DIR` to choose a private cache. The default is `$XDG_CACHE_HOME/fitness` or `$HOME/.cache/fitness`. Once a day, a run deletes releases unused for 30 days or superseded, never the running engine, its checks or an exact pin. Delete an unused version's cache directory to reclaim its older copies.

For offline use, save the folder `--install-only` prints and invoke its `fitness`. `fitness prefetch` downloads every check the repo pins, for a CI cache or offline use. Offline, the installer runs its cached bundle, and the engine matches against the last cached release index, however old.

### Pick a version

Upgrade or roll back with `--version VERSION`; `--version latest` is explicit opt-in. The action's `version` input follows the same rules. An exact action tag loads its installer; a major tag such as `v1` loads its newest release, and other refs load the latest.

## Network waits

Each network read first prints the host it asks and how long it waits. The latest release lookup and the hash manifest give up after five seconds. A failed lookup falls back to the recorded or newest installed version with one warning. The bundle download waits up to two minutes and prints its size before it starts, because it has no fallback.

The runner, `gh` and git reach the network through `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY`, and git also reads its `http.proxy` setting. A run with `local-branch`, `dependency-currency` beside a root `package.json`, or a commit message linking an Issue first probes the GitHub API host. The host is `GITHUB_API_URL` when set, else `api.github.com`, or `GH_HOST` for GitHub Enterprise Server. The probe connects once, through the proxy, within two seconds.

When the probe fails, those checks, `workflow-ref-exists` and the pre-push gate report info naming the host and proxy, without connecting. `issue-link-once` skips its open PR read and still judges the branch commits. Uncached checks requiring `github` or `network` are skipped as offline, and Go checks run with `GOPROXY=off`, failing at once on a missing module. A plain commit probes nothing, and when the probe passes, a slow registry or proxy still ends at the 60s fast total.

## Tests

Go tests use a local HTTP server for download failures, unsafe archives, cache repair, and parallel installs. Native release tests run the compiled installer, a real check, a commit hook, and the root action with Go absent from PATH.

## Skills

`--link-skills <folder>` installs the release, links each bundled skill into the folder, and runs no checks. Repeat the flag for more folders. A missing, broken or older-bundle link is written again; a real folder or another link stays.
