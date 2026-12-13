# fitness-install

Installs a pinned release and runs Fitness without compiling consumer code.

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

## Commit hook

After downloading the installer, run this once from the consumer repository root:

```bash
"$HOME/.local/fitness/fitness-install-1.2.0-linux-amd64" --install-hook -- --policy=external --all
```

This installs a compiled Go `pre-commit` executable and its check settings into Git's active hook directory. With no commit-msg hook, its `semantic-commit` judges the branch's earlier commits, so a bad subject fails the next commit. It refuses to replace existing hooks or their settings. No shell wrapper, Go toolchain, or automatic file fix is involved.

The hook checks working-tree files, not an isolated staged snapshot. A failed check blocks the commit; CI runs independently of local hooks. Teams with an existing hook manager can invoke the installer through that manager instead.
