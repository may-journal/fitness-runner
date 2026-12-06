# Check protocol

The runner invokes each check as `fitness-check-<name> --root <dir> [args…]` with cwd set to the repo root. Context arrives in `FITNESS_*` environment variables: staged files, changed files, tracked files, enabled check names, and the commit message for the commit checks.

- stdout: one JSON result object, whose fields are documented in the code: `go -C go doc ./pkg/checkkit Result` and `go -C go doc ./pkg/checkkit Finding` print them
- stderr: human display output (banners, tool passthrough)
- exit code: 0 when the check passed, 1 when it found problems, 3 when it could not judge and says why in `info`
- `--describe`: prints check metadata (name, stage, context-inline arg, blob flag, protocol) so the runner needs no registry

The runner runs the `--describe` handshakes side by side, then runs the fast checks in catalog order, one per core. Checks that declare `"stage": "tests"` in `--describe` start at once beside them, outside the pool. A compiled check whose handshake runs past the handshake's two seconds among the others gets one more try. A script never does, so its work never runs twice.

No check has its own time limit. The fast checks share one 60s total and the test runners one 450s total, both from the pool's start. Past a total, the run stops that stage's checks, with each one's process group, and names the slowest. Results render as a summary table in catalog order, and the run exits 1 when any check fails.

## Discovery and versions

The runner finds each installed `fitness-check-<name>` program in the `FITNESS_CHECKS_DIR` folder, then beside `fitness`, then in each absolute `PATH` folder. The first program of a name wins. A link to a fitness executable is the engine's own check, never an installed one.

`--describe` reports a `protocol` number, and a check that reports none speaks protocol 1. The runner sets `FITNESS_PROTOCOL` to the protocol it speaks, for the handshake and the run. A check of another protocol stops the run before any check starts, naming the check, both numbers and the command that reinstalls it.

Every check but `local-branch`, which the engine judges itself, is an installed fitness-checks program. A selected check that is not installed fails the run, naming its install command. `fitness --no-builtins` also turns `local-branch` off; as a flag, it never reaches the git hooks a run starts.

## Check versions

A repo pins the checks it installs in `.fitnessrc.json`, each to a major or an exact release:

```json
{ "checkVersions": { "markdown-links": "v1", "gofmt": "v1.0.0" } }
```

A `*` pin gives every released check that pin, and a check named on its own keeps its own. Unset or empty, the repo installs every check fitness-checks releases at its current major, `v1`. `fitness check-versions` prints each check with its pin. It fails on a malformed pin or name, and on `local-branch`, which stays in the engine; other commands ignore the key.

## Git calls

Each git call the runner makes, such as `git ls-files`, gets ten seconds. A stalled call ends the run as a setup error naming it.

On macOS, `/usr/bin/git` is a launcher that finds the developer tools' git again on every call. When `PATH` finds only that launcher, `gitx` finds the git it would start once and starts it for each call. It looks in `DEVELOPER_DIR`, then the directory `xcode-select` chose, then the command line tools. Any other git on `PATH` stays the one that runs.

## Progress

The runner prints `→ <name>` as each check starts. On a terminal, or with `FITNESS_PROGRESS=1`, it prints a heartbeat every five seconds. The heartbeat has one line per running check, such as `… 12s  running: cspell (limit 58s)`, the limit being what the fast total left when the check started. Off a terminal, as in Actions, a check prints that line once when it passes half its limit.

The runner holds each check's stderr until the run ends. When only one check is still running, its stderr streams live, and the summary does not print it again. A timed-out row adds the last line the check wrote to stderr, which shows where it stopped.

## Findings

A check may add structured findings beside its error lines, so an agent need not parse prose. `fitness --format=json` prints every check's result and findings to stdout and moves the table to stderr. A check without findings gets one per error line. The doc comments on `runReport` in `go/cmd/fitness/format.go` give the output's fields.

## Info

A check that cannot judge reports info. Causes include a panic, an error from `Run`, a start error, or output that is not JSON. An exit other than 0 or 1 counts too, while a timeout still fails. A failed `--describe` adds info, and the check runs with defaults.

Info rows show as `info` with an "N info" total. They never change the exit code, locally or in GitHub Actions. A printed result with `ok: false` still fails, whatever the exit code.

## Required checks

A CI job may need proof that a check really ran. A required check that cannot judge fails the run with exit 1, and its row shows `failed` with the cause. Every other check keeps reporting info.

```json
{ "requiredChecks": ["go-test", "cspell"] }
```

`--require=go-test,cspell` names them on the command line. Both sources merge as one set, under either policy. A name that is no known check fails setup, and the error lists the known names. A timeout already fails, and a check no file reaches still skips.

`--require` naming a check the run leaves out fails setup, as does `requiredChecks` naming one that `disabledChecks` turns off. A password prompt that git or ssh refused fails a required check too.

## Environment errors

Shared helpers in `go/pkg` mark an environment error with `checkkit.Internal`, so a check can report it as info. `checkkit.Exec` tells a tool that could not start or was killed by a signal from one that ran. A language module's tool runner also reports sandbox text that `checkkit.SandboxText` spots, such as `dial tcp`, the same way.

A tool-wrapper check reports info, never a failure, when its tool is missing, could not start, or was killed. It does the same when the tool exits non-zero without a finding it can parse, and `checkkit.NoVerdict` quotes the tool's last lines. Parsed findings and threshold misses still fail.

`gitx.Repo` returns git errors and probes a clone for a shallow history, no origin, or a detached HEAD. A missing `gh`, an auth or network failure, or a read timeout is an environment error too.

## No password prompts

Checks run with `GIT_TERMINAL_PROMPT=0`, `GH_PROMPT_DISABLED=1` and ssh in batch mode, which `gitx.NoPrompt` returns. Git, ssh and gh then fail at once instead of waiting for a password on the terminal. The hooks, the pre-push gate and the installer set the same for their own runs.

A user's own `GIT_SSH_COMMAND`, `GIT_SSH` or `core.sshCommand` stays, and a credential helper still answers. A check that did not pass, whose output holds git's `terminal prompts disabled` or ssh's `Permission denied` line, shows as info naming the remote.

## Blob input

A check can judge a GitHub blob, an Issue or PR body, instead of a file tree. Given `--body-file`, it reads that body and reports it as one file. Checks never call GitHub themselves.

The `issue-check`, `plan-check`, `pr-check`, `close-check`, and `comment-check` commands fetch the blob and run their declared checks on it. They then hand the findings to an after-effect in `go/internal/aftereffect`. It comments, labels, hides old verdicts, reopens, or replies to a comment and reacts. A GitHub read a rule needs, such as an epic's sub-issues, stays in the command: `issue-check` compares them with the list `epic-structure` judges.

`dupe-check` runs no check. It scores an issue's words against older issues, and its after-effect keeps one note or closes the issue as a duplicate.

### Judging a draft

A check that reads `--body-file` declares `"blob": true` in `--describe`, or a `files` pattern that names the body paths' folder. `fitness --blob <text>`, or `--blob -` for stdin, judges the text at `.fitness/blob.md`, and `--as <path>` names another path, such as `x.go`. Each such check whose patterns reach that path judges the text, and the rest are listed as skipped.

The run sets `FITNESS_BLOB`, so a body check passes inert on text of another kind and is listed as not applying. A check named in `--checks` always judges a text its patterns reach.

`--checks=name,name` narrows the set. It exits 0 when all pass and 1 on a finding. A missing or empty text, no blob check selected, `--all`, or a check name exits 2.

## Local branch metadata

`local-branch` runs PR and Plan checks locally. Full Fitness and pre-push include it; pre-commit excludes it. `fitness branch-check` is its alias. Actions keeps its existing metadata commands.

No PR skips; invalid metadata fails, including unfinished draft checklists, and a read that GitHub or git cannot answer reports info. Reads are bounded and never change GitHub state. See [local-branch](../go/cmd/fitness-check-local-branch/doc.go) for discovery, forks, selection, and retry behavior.

## Documents

Every input a run judges is a document with a path, so one `files` pattern decides which checks it reaches. A file's path is its own, and `checkkit` exports a virtual path for each other input.

| Input | Virtual path |
| --- | --- |
| Commit message | `.git/COMMIT_EDITMSG` |
| Branch history | `.git/logs/HEAD` |
| Pull request body | `.fitness/github/pull/body.md` |
| Issue body | `.fitness/github/issue/<kind>.md`, such as `plan.md` |
| Comment | `.fitness/github/comment/body.md` |
| Piped text | `.fitness/blob.md`, or the `--as` path |

A scoped run's documents are its files, the branch history, and the commit message when it judges one. A GitHub command judges each body at its path, and skips a check whose patterns leave that path out. A run that reaches `local-branch` fetches only the checks the branch's PR and Plan bodies need.

`scope` and `blob` are deprecated, and `checkkit.Effective` maps them onto `files`, `exclude` and `requires`. Scope `blob` finds only the body paths, scope `git` the commit message and history, and a check's own `files` wins. A check excludes each virtual path it does not read, such as a body when it reads no text. Scope `git` requires `history`, scope `github` requires `github`, and `fitness explain` shows the mapped fields.

## Applicability

Org mode runs every check, so each owes the runner one more rule. In a repo it does not apply to, it passes with `filesChecked: 0`. The contract test in `go/cmd/fitness/contract_test.go` builds every check and holds each to this and to a matching `--describe` name. The few checks that apply everywhere, such as `semantic-commit`, are listed there with a reason.

A check's `requires` names what it needs beyond its documents, and a run lacking one lists the check as skipped, saying why. `fitness --blob` skips one requiring `repo`, `diff` or `history`, and a run of no changed files, such as `--all` or `--dir`, one requiring `diff`. When the GitHub probe gets no answer, a run skips an uncached one requiring `github` or `network`. A cached one runs and judges what it can, while any run skips a requirement this fitness does not know.

## Reused passes

A local run of two or more checks reuses a check's last clean pass while its inputs hash the same. It starts no process for that check. A clean pass exits 0 with no error, note or line on stderr, and a run reuses it for up to a day.

The inputs are the check's program, its `--describe` answer and the run's arguments. They hold `PATH`, `HOME` and every `FITNESS_` and `GIT_` variable. They also hold the content of the files the check reads. So a change to one file starts only the checks that read it.

### The files a check reads

A check that requires `repo` reads every tracked file. Any other check reads the tracked, scoped and staged files that its `files` and `exclude` patterns find, and those its `needs` pattern finds. Every check also reads `.fitnessrc.json` and each `.gitattributes` file, and all but a `names` check read the names of all tracked files. So a new, moved or deleted file starts those checks again.

A check that reads the content of any other file must require `repo`, or widen its `files` pattern to find that file.

The run names a file by the blob and mode git's index holds for it. It reads only the files `git diff-files` lists as changed since staged, and those the index lacks or git assumes unchanged. So a file written again with the same content starts no check.

### Checks that read names

A check that reads only paths, such as a filename rule, sets `cache` to `names`. It then reads the names its patterns find and whether each is on disk, `.fitnessrc.json` and each `.gitattributes` file, and never their content. So an edit starts it again only when the set of paths it finds changes. One that also requires `repo` reads the names of all tracked files.

### What never reuses a pass

A script never does unless it sets `cache` to `files` or `names`, which says its verdict follows only the files it declares. A test runner reuses a pass as any check does, so its patterns must find every file its tests read. No check that requires `diff`, `history`, `github` or `network` does, nor one whose `files` pattern finds the commit message. So a check that reads any of those must declare it.

A check whose verdict follows something else a run cannot see, such as the clock or an ignored file, sets `cache` to `never`.

A run in GitHub Actions reuses nothing. Neither does a run of one check, such as `fitness cspell`, or any run with `FITNESS_NO_CACHE` set. A reused pass shows as any pass does, with its saved file count.

## Changed files

A scoped run lists changed files in `FITNESS_CHANGED_FILES`: the staged files locally, or a pull request's diff against its base. A push to `main` or `fitness --all` leaves it unset, so every file is checked.

A check that compares files cuts its corpus to what the change can alter. duplicate-code compares the changed files with tracked files sharing their endings, as it compares only files of one format. The six `architecture-*` checks read nothing when no changed file is a view, requirement doc, product or tool source, manifest or `.gitattributes`. An unscoped run keeps every check's full walk.

`fitness --dir=<folder>` leaves it unset too. It names a file in `FITNESS_SCOPE_FILE` that lists the folder's files, one per line. `checkkit.ChangedFiles` reads either list, and `checkkit.DiffFiles` reads only the changes.

## Package roots

A monorepo names its package folders once with `"packages": ["cmd/*"]` in `.fitnessrc.json`, a list of folder globs the engine owns. Each run of the repo lists the matched roots in `FITNESS_PACKAGES`, repo-relative and sorted, one per line, for every check. A glob matching no folder of tracked files stops the run, naming it.

Without the key the variable is unset and nothing changes, as in a `--blob` run, which judges only its text.

`checkkit.PackageRoots` returns the roots, or `.` alone when none are set, so a check judges each package on its own. The protocol version stays the same, and an older check ignores the variable.

## Pull request stages

A pull request run of the whole suite takes two stages. Stage 1 sets the list and reports its table, and a failure ends the run. Stage 2 runs the suite again with the list unset and fails on any finding. It then lists the files the pull request does not change apart from the changed ones.

A named check, `--dir`, or a diff git cannot compute keeps one stage, so check out with `fetch-depth: 0`. The `--json` report and `--format=json` hold the last stage run. The git hooks never run stage 2.

A repo too large to scan whole on each pull request sets `"scopedPullRequests": true` in `.fitnessrc.json`. Its pull requests run stage 1 alone, and a push to main still scans every file.

## Config

Optional `.fitnessrc.json` at repo root:

```json
{
  "planApprovers": ["your-login"]
}
```

Org mode runs every check; each passes clean when it does not apply. A leftover `checks` list is ignored with a warning in org mode.

External mode sets `"policy": "external"` and runs all checks by default; a nonempty `"checks"` list is an optional filter. `--policy=external --checks=name,name` can set both on the CLI; CLI selection replaces the entire config list. Unknown, empty, and duplicate names fail. See [external CI examples](ci.md) for complete setup.

## Config keys

A check lists the keys it reads in its `--describe` `config` field, each a top-level key holding its own keys. Each entry gives `key`, `type`, `description` and, when set, `default`, the shape `conf.KeysOf` builds from a Go options struct. `fitness config schema`, `fitness config` and `fitness explain` show these keys beside the engine's own. One check owns each key, so two that declare it fail `fitness config`, naming both.

The schema lists the keys of every installed check, even one such as `go-test-coverage` that runs only when a repo names it.

## Local checks

A repo adds its own checks as `fitness/<name>/` folders, as [local checks](local-checks.md) describes. `"localChecks": "<dir>"` names one more directory inside the repo, which may also hold executable `fitness-check-<name>` files. Each follows this protocol and runs in the same suite, hooks, and CI, searched before the installed checks. A folder check may skip `--describe`, and a handshake may add `minFitness`, the oldest fitness that runs the check.

A new name runs after the installed checks under either policy. An installed check's name replaces that check only in external mode, and the run names it; org mode refuses, as [ADR 0009](https://github.com/may-journal/fitness-runner/issues/861) decides.

A missing or empty directory fails the run, and so does a path or symlink that leads outside the repo. So does a check without execute permission, or one named like a `fitness` subcommand. Blob mode (`--blob`) and the GitHub body checks, such as `pr-check`, use the same local and disabled checks.

## Disabled checks

External mode turns checks off with `"disabledChecks": ["name"]`, after any `checks` filter. Each name must be a known check, listed once, and at least one check must remain. The git hooks skip a disabled check too, and pre-push drops its Plan gate when `plan-trailer` is off. Org mode refuses the key under the same ADR, so its repos fix the findings instead.

## Every tracked file

File checks judge every tracked file through `walkfs`; outside git, everything but `.git`. A file `walkfs.ScanFiles` cannot read is skipped and named as info, and the other files are still judged. A config setting `ignore`, `skipTheseDirectories`, or `proseBudget.exempt` fails.

A run of several checks lists tracked files once, in a temporary file that `FITNESS_TRACKED_FILES` names. The runner reads modes from `git ls-files --stage`, drops symlinks and submodules, and stats the rest once, in parallel. The file holds the root, the index path and its stamp, then each regular file on disk, every entry NUL-terminated. An interrupted run stops its checks and removes the file.

A check uses the list only when its root matches `--root` and the index stamp is unchanged, and then stats no file. Otherwise, as when run alone or outside git, it lists its own files and stats each tracked path it matches. Each check process lists a root at most once, and asks `check-attr` about each file's `linguist-generated` mark at most once, batching each walk. Checks run with `GIT_OPTIONAL_LOCKS=0`, so their own `git status` never rewrites the index.

## Code view and comment view

A run of several checks reads each file once, through the shared reader in `go/pkg/comments`. It writes two views of each to a temporary folder that `FITNESS_VIEWS_DIR` names. The code view blanks every comment to spaces, so lines and columns stay put. It keeps what a tool reads in a comment:

- Go directives, the generated-file line, cgo preambles and Go example output.
- `cspell:` and `shellcheck disable=` directives, and ESLint and SwiftLint ones.
- `duplicate-code:` and `jscpd:` markers, and shebangs.

The comment view lists each comment block as prose, placed beside the code it describes.

Every code check reads the code view through `comments.CodeFile`, so commented-out code never counts. The prose checks read the comment view through `comments.Judge`, with the limits Markdown has. A view counts only while its file keeps the time it was read at. Otherwise, as when it runs alone, a check builds both views from the same reader.

## Checks that read whole files

A few checks hand whole files to a tool that reads comments the way the compiler does, so no view can stand in. These are gofmt, go-vet, go-test, go-test-coverage, go-complexity through Go's parser, eslint, prettier, swiftlint, checkstyle, spotless, java-test and the Vitest run of vitest-coverage-full. cspell spells each whole file, which is both views laid over each other, so its `cspell:` directives still cover the comments. gitignore-why judges whether a comment sits above each entry, which neither view holds alone.

