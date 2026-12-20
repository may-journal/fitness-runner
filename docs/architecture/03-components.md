# Components

```mermaid
C4Component
    title Fitness binary and tools

    Person(developer, "1 Developer")

    Container_Boundary(cli, "Fitness binary (go/cmd/fitness)") {
        Component(main, "2 CLI entry", "Go")
        Component(config, "3 Config loader", "Go", ".fitnessrc.json")
        Component(resolve, "4 Check resolver", "Go", "allChecks from the module registry")
        Component(execute, "5 Execution pool", "Go", "goroutines + group kill")
        Component(output, "6 Results renderer", "Go", "pkg/render")
        Component(check, "7 local-branch", "Go", "go/cmd/fitness-check-local-branch")
    }

    Container_Boundary(shared, "Shared internals") {
        Component(kit, "8 checkkit protocol", "Go", "go/pkg, go/internal, go/check, go/docs")
    }

    Container_Boundary(tools, "Install, release and CI tools") {
        Component(tool, "11 Tool binary", "Go", "go/cmd/fitness-install, go/cmd/fitness-release, go/cmd/fitness-ci, go/cmd/fitness-bugs")
    }

    Container_Boundary(own, "Repo checks (fitness/)") {
        Component(repo, "12 Repo check", "Go", "fitness")
    }

    System_Ext(peers, "9 Peer tools", "each language module's formatters, linters and test runners")
    System_Ext(git, "10 git")
    System_Ext(installed, "13 Installed check", "a fitness-checks program")

    Rel(developer, main, "A")
    Rel(main, config, "B")
    Rel(main, resolve, "C")
    Rel(resolve, check, "D")
    Rel(main, git, "G")
    Rel(main, execute, "H")
    Rel(execute, check, "I")
    Rel(main, output, "J")
    Rel(check, kit, "E")
    Rel(installed, peers, "F")
    Rel(main, kit, "K")
    Rel(tool, kit, "L")
    Rel(main, check, "M")
    Rel(execute, repo, "N")
    Rel(repo, kit, "O")
    Rel(execute, installed, "P")

    UpdateElementStyle(developer, $bgColor="#334155", $borderColor="#1e293b", $fontColor="#ffffff")
    UpdateElementStyle(main, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(config, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(resolve, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(execute, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(output, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(check, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(kit, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(tool, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(repo, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(peers, $bgColor="#64748b", $borderColor="#475569", $fontColor="#ffffff")
    UpdateElementStyle(git, $bgColor="#64748b", $borderColor="#475569", $fontColor="#ffffff")
    UpdateElementStyle(installed, $bgColor="#64748b", $borderColor="#475569", $fontColor="#ffffff")
```

```mermaid
C4Component
    title Legend

    Person(p, "Person", "Human or agent actor")
    Container_Boundary(cb, "Container boundary") {
        Component(c, "Component", "Tech", "Logical unit")
    }
    System_Ext(e, "External", "Outside our boundary")

    UpdateElementStyle(p, $bgColor="#334155", $borderColor="#1e293b", $fontColor="#ffffff")
    UpdateElementStyle(c, $bgColor="#b45309", $borderColor="#92400e", $fontColor="#ffffff")
    UpdateElementStyle(e, $bgColor="#64748b", $borderColor="#475569", $fontColor="#ffffff")
```

Numbers on nodes and letters on arrows match the callout table.

| #   | Description                                                                                             | Why                                                         |
| --- | ------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------- |
| 1   | Developer or agent invokes `fitness`.                                                                   | Same entry as system context.                               |
| 2   | `go/cmd/fitness`: `main.go` routes the subcommands, else argv, resolve, execute, render.               | No build step, no interpreter startup.                      |
| 3   | Loads `.fitnessrc.json` (stdlib encoding/json); a lone legacy script config earns a migration hint.     | Config a compiled runner can parse anywhere.                |
| 4   | Ordered check list: the CLI name, else `allChecks`, which the language module registry lists.           | One place for check resolution (single name or full list).  |
| 5   | Bounded goroutine pool; a stage's total running out kills each of its checks' process groups.            | Parallelism bounds wall-clock at the slowest check.         |
| 6   | Renders the results table + totals line from collected outcomes, in dispatch order.                     | User-visible pass, fail and info summary.                   |
| 7   | `local-branch` (`go/cmd/fitness-check-local-branch`), the one check built into fitness. | The engine judges this check itself. |
| 8   | `checkkit` defines the protocol types and main scaffolding; walker, git, markdown, render helpers. The public `go/check` SDK wraps it for a repo's own Go checks, and `go/docs` embeds the guide topics. | One implementation shared by every check binary.            |
| 9   | An installed check execs the real peer tool, found the way its language module finds tools.             | Orchestration, not reimplementation.                        |
| 10  | `git diff --cached --name-only` for staged file context.                                                | Pre-commit and partial runs.                                |
| 11  | The installer, the release tool, `fitness-ci` and `fitness-bugs`, one static binary each.               | Shipped beside the bundle or built by CI or a script; not part of any run. |
| 12  | A check in the repo's `fitness/` folder: a Go program on the check SDK, or any executable. | A repo writes its own rules without forking fitness. |
| 13  | Each other check, a fitness-checks program the installer or the runner put in the checks folder. | Checks ship and version apart from the engine, as [the split ADR](https://github.com/may-journal/fitness-runner/issues/1015) decides. |
| A   | User-facing invocation.                                                                                 | Sole human entry point; all else is internal wiring.        |
| B   | Entry loads config before argv resolution.                                                              | `.fitnessrc.json` drives order, subset, and options.        |
| C   | Entry delegates to the resolver first.                                                                  | Resolve before execute.                                     |
| D   | Resolver maps a name to its `fitness-check-<name>` program and collects its `--describe` metadata.      | Timeout and context-inline metadata without header parsing. |
| E   | local-branch builds on checkkit for protocol emit and env context, as every installed check does.       | Contract every check satisfies.                             |
| F   | An installed tool wrapper execs its peer binary and parses its output.                                  | The check owns tool invocation and judgment.                |
| G   | Runner exports `FITNESS_STAGED_FILES` before dispatch.                                                  | Checks receive consistent context.                          |
| H   | Run loop dispatches each check to the pool.                                                             | Ordered dispatch; buffered, ordered output.                 |
| I   | Pool starts the fitness binary as `fitness-check-local-branch`, with `--root` and env context.         | local-branch runs as any other check does.                  |
| J   | Run loop prints the table after all checks finish.                                                      | Single summary per invocation.                              |
| K   | Entry builds on checkkit, conf, selection, render, and report.                                          | The runner shares the protocol it asks checks to speak.     |
| L   | Tools build on the release, distribution, and changelog packages.                                       | One implementation of versions and bundles.                 |
| M   | Entry links local-branch through `checks.go` and runs it under that program name.        | The binary dispatches on argv[0] or `fitness check local-branch`. |
| N   | The pool runs each repo check as its own process, as it runs an installed one. | One execution model for every check. |
| O   | A Go repo check builds on checkkit through the public SDK. | The protocol lives once. |
| P   | Pool starts each installed check's own program, with `--root` and env context. | Installed checks ship and version apart from the engine. |

## Resolve check specs (priority)

`go/cmd/fitness` produces an ordered name list. It resolves each name to a local check, else `local-branch`, which the engine judges itself, else an installed `fitness-check-<name>` program:

1. A CLI name (`fitness prettier`) runs only that check; a name with no installed check is an error naming its install command.
2. Otherwise, every installed check minus [ignores](../../go/pkg/lang/ignores): unclaimed ones sorted, then each [language module](../../go/pkg/lang/langs/langs.go)'s, sorted.

Every check runs in every repo and passes clean with zero files when it does not apply. A name with no check of that name fails the run. A leftover `checks` key in `.fitnessrc.json` is ignored with a one-line stderr warning. Each language module reads its own check options from that file, so the shared loader names no language.

Single-check mode bypasses the list. Passthrough args after the spec reach the check. A check whose `--describe` declares a context-inline argument has that value extracted into the environment and stripped from passthrough. The commit checks declare `--message`.

## Helpers the installed checks link

fitness-checks links the public `go/pkg` packages, such as the language modules, the coverage [goal](../../go/pkg/goal/goal.go) and the [codemodel](../../go/pkg/codemodel/model.go) the architecture checks read. Readers that read tokens relate names through one shared walk, as [ADR 0008](https://github.com/may-journal/fitness-runner/issues/860) decides. Each check's README there says what it reads.

## Run context (environment)

| Variable                 | Source                                      |
| ------------------------ | ------------------------------------------- |
| `FITNESS_CHECK_NAME`     | resolved name of the running check          |
| `FITNESS_ENABLED_CHECKS` | names in this run, newline-separated        |
| `FITNESS_STAGED_FILES`   | git staged paths (node_modules stripped)    |
| `FITNESS_CTX_MESSAGE`    | `--message` value for context-inline checks |

Built by the runner before dispatch, not a separate registry.

## Subcommands

Before the run loop, the CLI entry routes a few subcommands. Each one lets a git hook or workflow step shrink to one line, while the logic stays in tested Go.

| Subcommand            | Does                                                                                  | Why                                                   |
| --------------------- | ------------------------------------------------------------------------------------- | ----------------------------------------------------- |
| `fitness init`        | Points `core.hooksPath` at a shipped `.fitness-hooks`, else writes the shims to `.githooks`. | A repo pulls its hooks by version, never copies them. |
| `fitness hook <name>` | Repairs a stale `core.hooksPath`, then runs the logic the shims call. | Hook logic lives in one place, not in each repo.      |
| `fitness pr-check`    | Judges a PR's title, body, one linked changelog entry, and the issues it closes.   | The PR check workflows run one step.                  |
| `fitness issue-check` | Judges an issue by its kind label: its template's shape and the kind's checks; its after-effect comments and labels the verdict. | The issue check workflows run one step. |
| `fitness plan-check`  | `issue-check` for Plan issues only.                                                  | Repos on plan-check-reusable keep working.            |
| `fitness close-check` | Judges a closed issue with `issue-checklist`; its after-effect reopens it once.       | The close check workflows run one step.               |
| `fitness dupe-check`  | Scores an issue against older ones; its after-effect keeps one note and may close it. | The dupe check workflows run one step.                |
| `fitness comment-check` | Judges a drafted comment from `--blob`, or each new issue and PR comment; its after-effect replies and reacts. | Agents and the comment check workflows share one judgment. |
| `fitness strip-front-matter` | Deletes the fitness keys from tracked Markdown's front matter, drops a block left empty, and lists each file. | A repo drops the keys no check reads now. |
| `fitness comments` | Prints each code comment block with its line, language and kind, from the one shared reader in `go/pkg/comments`. | Every check reads comments the same way. |
| `fitness dependabot-pr` | Fixes a Dependabot pull request's title, links its bump issue, and commits its changelog entry, so `pr-check` judges it like a person's. | Dependency updates pass the same PR bar. |
| `fitness claude-hook` | Judges what a Claude Code hook event on stdin names: an edited file, a `gh` body before it posts, or a stop's changed files. | An agent sees findings while it works. |

`go/internal/metadata/github.go` declares each workflow subcommand as its checks and an after-effect from `go/internal/aftereffect`. For `issue-check`, `go/internal/metadata/kinds.go` reads each kind from `.github/ISSUE_TEMPLATE` and adds the rules a kind label names. The local-branch check shares their judgments. Only after-effects write to GitHub, through the `gh` CLI.

## Checks

Each check is its own [fitness-checks](https://github.com/may-journal/fitness-checks) program, whose README states its rule. The engine runs only `local-branch` itself. The [fitness skill](../../skills/fitness/SKILL.md) shows how to read any of them:

- `issue-check`, `pr-check`, `close-check`, and `comment-check` judge a GitHub blob with installed checks, then react; [`fitness --blob`](#blob-input) judges any text
    - `issue-check` picks each issue's checks by its kind label and `.github/ISSUE_TEMPLATE`; `plan-check` is its Plan-only alias
    - `dupe-check` runs no check; it notes when a new issue's words repeat an older issue's
- Each [language module](../../go/pkg/lang/langs/langs.go) claims its checks; one passes when its language is absent, and names the install when its tool is
- `pr-check` holds a PR to one [entry file](https://github.com/may-journal/fitness-checks/blob/main/cmd/fitness-check-changelog/README.md#entry-files), which the description links and never copies a bullet of

Org mode runs every check in the runner's order ([go/cmd/fitness/main.go](../../go/cmd/fitness/main.go)). Each detects whether it applies. External mode also runs all checks by default, with an optional `checks` filter; see [repo policy](../../go/cmd/fitness-install/main.go). A repo can add its own [local checks](../../go/check/check.go), and an external repo can [disable checks](#disabled-checks).

## List the checks

`fitness list` names every check this repo can run, installed, local or `local-branch`, in run order. Each row gives the check's summary, its scope, its stage, and whether the repo's config enables it. `fitness list --json` gives the same fields for an agent; `fitness check --list` prints the engine's own check.

A scope, declared in the check's `checkkit.Describe`, says what it reads: `files`, one given `blob` of text, `git` history, or live `github` metadata. An installed check's summary is the first sentence of its README. The engine's own check reads its rule from [go/docs/runner](../../go/docs/runner), and `go generate` lists it here:

<!-- begin fitness checks -->
<!-- Code generated by `fitness-release checks` from the local-branch page in go/docs/runner; DO NOT EDIT. -->

- `local-branch`: Runs PR and Plan judgments locally.

<!-- end fitness checks -->

The full list of installable checks is the [fitness-checks cmd folder](https://github.com/may-journal/fitness-checks/tree/main/cmd). The local [generated check](../../fitness/generated/README.md) fails when a generated region is stale.

## Explain a check

`fitness explain <check>` prints the check's documentation and the `.fitnessrc.json` keys its `--describe` declares. The engine's own check reads it from [go/docs/runner](../../go/docs/runner), and a local check from its README. Any other check gives its summary. `--json` gives the name, summary, scope, stage, and body.

`fitness docs` lists the guide topics, and `fitness docs <topic>` prints one. Each topic is a Markdown file in [go/docs](../../go/docs), such as `config.md`, which the binary embeds. Its first paragraph after the title is the one-sentence summary that the list shows.

## Front matter

A Markdown file needs no front matter. Never add `fitnessFunctions` or `relatedConfigurations`: no check reads them, and each check finds its files by path. `fitness strip-front-matter` deletes both keys where they remain, as the [strip-front-matter skill](../../skills/strip-front-matter/SKILL.md) shows. Front matter another tool reads, such as an issue template's `name` and `labels`, stays.

## Shared configs

The opinionated tool configs are embedded inside the check binaries ([internal/sharedconf](https://github.com/may-journal/fitness-checks/blob/main/internal/sharedconf)). They materialize to a cache directory on demand. When a check needs a config, the repo's own config file wins.

Next comes an installed copy of the shared config package, and the embedded copy is the final fallback. A config may name plugins the consumer repo must install, which is the check's peer-tool contract.

## Protocol

The runner invokes each check as `fitness-check-<name> --root <dir> [args…]` with cwd set to the repo root. Context arrives in `FITNESS_*` environment variables: staged files, changed files, tracked files, enabled check names, and the commit message for the commit checks.

- stdout: one JSON result object, whose fields are documented in the code: `go -C go doc ./pkg/checkkit Result` and `go -C go doc ./pkg/checkkit Finding` print them
- stderr: human display output (banners, tool passthrough)
- exit code: 0 when the check passed, 1 when it found problems, 3 when it could not judge and says why in `info`
- `--describe`: prints check metadata (name, stage, context-inline arg, blob flag, protocol) so the runner needs no registry

The runner runs every `--describe` handshake at once, then starts every check at once, so no check waits for another. Those that read GitHub or the network start first, then those that declare `"stage": "tests"`, then the rest. A compiled check whose handshake runs past the handshake's two seconds among the others gets one more try. A script never does, so its work never runs twice.

No check has its own time limit. The fast checks share one 60s total and the test runners one 450s total, both from the pool's start. Past a total, the run stops that stage's checks, with each one's process group, and names the slowest. Results render as a summary table in catalog order, and the run exits 1 when any check fails.

## Discovery and versions

The runner finds each installed `fitness-check-<name>` program in the `FITNESS_CHECKS_DIR` folder, then beside `fitness`, then in each absolute `PATH` folder. The first program of a name wins. A link to a fitness executable is the engine's own check, never an installed one.

`--describe` reports a `protocol` number, and a check that reports none speaks protocol 1. The runner sets `FITNESS_PROTOCOL` to the protocol it speaks, for the handshake and the run. A check of another protocol stops the run before any check starts, naming the check, both numbers and the command that reinstalls it.

Every check but `local-branch`, which the engine judges itself, is an installed fitness-checks program. A selected check that is not installed fails the run, naming its install command. `fitness --no-builtins` also turns `local-branch` off; as a flag, it never reaches the git hooks a run starts.

## Check versions

Every check downloads in one bundle, and a repo pins the bundle in `.fitnessrc.json` to a major or an exact release:

```json
{ "checkVersions": { "*": "v1" } }
```

Unset or empty, the repo installs the bundle's current major, `v1`. The pin resolves through the release index, read again after 5 minutes, and the archive must match its SHA-256. The bundle's checks run in one process, and `fitness-check-<name>` links to the bundle for scripts calling a check by name.

`fitness check-versions` prints each check with the bundle's pin, which older installers read to install each check alone. It fails on a malformed pin and on `local-branch`, which stays in the engine. Once the index lists a bundle, it fails on a pin of one check. While the index lists no bundle, each check installs from its own release as before.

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

A check can judge a GitHub blob, an Issue or PR body, instead of a file tree. Given `--body-file`, its only trigger, it reads that body and reports it as one file. Checks never call GitHub themselves, and a cross-file check like `mermaid-level-bleed` never opts in.

The `issue-check`, `plan-check`, `pr-check`, `close-check`, and `comment-check` commands fetch the blob and run their declared checks on it. They then hand the findings to an after-effect in `go/internal/aftereffect`. It comments with a verdict ending in a last-run line, labels, hides old verdicts, reopens, or replies to a comment and reacts. A GitHub read a rule needs, such as an epic's sub-issues, stays in the command: `issue-check` compares them with the list `epic-structure` judges.

`dupe-check` runs no check. It scores an issue's words against older issues, and its after-effect keeps one note or closes the issue as a duplicate.

### Judging a draft

A check that reads `--body-file` declares `"blob": true` in `--describe`, or a `files` pattern that names the body paths' folder. `fitness --blob <text>`, or `--blob -` for stdin, judges the text at `.fitness/blob.md`, and `--as <path>` names another path, such as `x.go`. Each such check whose patterns reach that path judges the text, and the rest are listed as skipped.

The run sets `FITNESS_BLOB`, so a body check passes inert on text of another kind and is listed as not applying. A check named in `--checks` always judges a text its patterns reach.

`--checks=name,name` narrows the set. It exits 0 when all pass and 1 on a finding. A missing or empty text, no blob check selected, `--all`, or a check name exits 2.

## Local branch metadata

`local-branch` runs PR and Plan checks locally. Full Fitness and pre-push include it; pre-commit excludes it. `fitness branch-check` is its alias. Actions keeps its existing metadata commands.

No PR skips; invalid metadata fails, including unfinished draft checklists, and a read that GitHub or git cannot answer reports info. Reads are bounded and never change GitHub state. See [local-branch](../../go/cmd/fitness-check-local-branch/doc.go) for discovery, forks, selection, and retry behavior.

## Documents

Every input a run judges is a document with a path, so one `files` pattern decides which checks it reaches. A file's path is its own, and `checkkit` exports a virtual path for each other input. A target path reaches only a check whose own `files` pattern finds it but no other file in its folder. `fitness claude-hook` gives such checks each Bash command, and `issue-check` each issue's title and labels.

| Input | Virtual path |
| --- | --- |
| Commit message | `.git/COMMIT_EDITMSG` |
| Branch history | `.git/logs/HEAD` |
| Pull request body | `.fitness/github/pull/body.md` |
| Issue body | `.fitness/github/issue/<kind>.md`, such as `plan.md` |
| Comment | `.fitness/github/comment/body.md` |
| Piped text | `.fitness/blob.md`, or the `--as` path |
| Bash command an agent runs | `.fitness/targets/bash-command.json`, holding `command` and `cwd` |
| Issue title and labels | `.fitness/targets/issue.json`, holding `title` and `labels` |

A scoped run's documents are its files, the branch history, and the commit message when it judges one. A GitHub command judges each body at its path, and skips a check whose patterns leave that path out. A run that reaches `local-branch` fetches only the checks the branch's PR and Plan bodies need.

`scope` and `blob` are deprecated, and `checkkit.Effective` maps them onto `files`, `exclude` and `requires`. Scope `blob` finds only the body paths, scope `git` the commit message and history, and a check's own `files` wins. A check excludes each virtual path it does not read, such as a body when it reads no text. Scope `git` requires `history`, scope `github` requires `github`, and `fitness explain` shows the mapped fields.

## Applicability

Org mode runs every check, so each owes the runner one more rule. In a repo it does not apply to, it passes with `filesChecked: 0`. The contract test in `go/cmd/fitness/contract_test.go` builds every check and holds each to this and to a matching `--describe` name. The few checks that apply everywhere, such as `semantic-commit`, are listed there with a reason.

A check's `requires` names what it needs beyond its documents, and a run lacking one lists the check as skipped, saying why. `fitness --blob` skips one requiring `repo`, `diff` or `history`, and a run of no changed files, such as `--all` or `--dir`, one requiring `diff`. When the GitHub probe gets no answer, a run skips an uncached one requiring `github` or `network`. A cached one runs and judges what it can, while any run skips a requirement this fitness does not know.

## Every run judges afresh

Every run starts each check it reaches and asks each program for its `--describe` answer. No pass, verdict or answer outlives the run, so a run is fast only when its checks are. Within one run, checks share what the runner read once, such as the tracked-file list.

A released check's release publishes `<tag>.describe.json`, the line its own build printed. The install saves it beside the program as `<program>.describe.json`, and a run reads that file in place of asking the program. A release without one leaves the file empty, and the run asks.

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

External mode sets `"policy": "external"` and runs all checks by default; a nonempty `"checks"` list is an optional filter. `--policy=external --checks=name,name` can set both on the CLI; CLI selection replaces the entire config list. Unknown, empty, and duplicate names fail. See [repo policy](../../go/cmd/fitness-install/main.go) for complete setup.

## Config keys

A check lists the keys it reads in its `--describe` `config` field, each a top-level key holding its own keys. Each entry gives `key`, `type`, `description` and, when set, `default`, the shape `conf.KeysOf` builds from a Go options struct. `fitness config schema`, `fitness config` and `fitness explain` show these keys beside the engine's own. One check owns each key, so two that declare it fail `fitness config`, naming both.

The schema lists the keys of every installed check, even one such as `go-test-coverage` that runs only when a repo names it.

## Disabled checks

External mode turns checks off with `"disabledChecks": ["name"]`, after any `checks` filter. Each name must be a known check, listed once, and at least one check must remain. The git hooks skip a disabled check too, and pre-push drops its Plan gate when `plan-trailer` is off. Org mode refuses the key under the same ADR, so its repos fix the findings instead.

## Every tracked file

File checks judge every tracked file through `walkfs`; only untracked files stay out, and outside git only `.git`. A file `walkfs.ScanFiles` cannot read is skipped and named as info, and the other files are still judged. A repo setting `ignore`, `skipTheseDirectories`, `proseBudget.exempt`, or cspell `ignorePaths` fails. A check whose tool has its own ignore file fails that file too, as its README says.

A run of several checks lists tracked files once, in a temporary file that `FITNESS_TRACKED_FILES` names. The runner reads modes from `git ls-files --stage`, drops symlinks and submodules, and stats the rest once, in parallel. The file holds the root, the index path and its stamp, then each regular file on disk, every entry NUL-terminated. An interrupted run stops its checks and removes the file.

A check uses the list only when its root matches `--root` and the index stamp is unchanged, and then stats no file. Otherwise, as when run alone or outside git, it lists its own files and stats each tracked path it matches. Each check process lists a root at most once, and asks `check-attr` about each file's `linguist-generated` mark at most once, batching each walk. Checks run with `GIT_OPTIONAL_LOCKS=0`, so their own `git status` never rewrites the index.

## Markdown and generated files

A Markdown check reads every ending GitHub renders as Markdown, plus MDX, as [mdx.Exts](../../go/pkg/mdx/mdx.go) lists them. The mermaid checks also read `.mmd` and `.mermaid` files as one diagram each, and a fence inside a blockquote, since GitHub renders it. cspell and duplicate-code skip files `.gitattributes` marks `linguist-generated`, such as lock files.

## Code view and comment view

A run of several checks reads each file once, through the shared reader in `go/pkg/comments`. It writes two views of each to a temporary folder that `FITNESS_VIEWS_DIR` names. The code view blanks every comment to spaces, so lines and columns stay put. It keeps what a tool reads in a comment:

- Go directives, the generated-file line, cgo preambles and Go example output.
- `cspell:` and `shellcheck disable=` directives, and ESLint and SwiftLint ones.
- `duplicate-code:` and `jscpd:` markers, and shebangs.

The comment view lists each comment block as prose, placed beside the code it describes.

Every code check reads the code view through `comments.CodeFile`, so commented-out code never counts. The prose checks read the comment view through `comments.Judge`, with the limits Markdown has. A view counts only while its file keeps the time it was read at. Otherwise, as when it runs alone, a check builds both views from the same reader.

## Checks that read whole files

A few checks hand whole files to a tool that reads comments the way the compiler does, so no view can stand in. These are gofmt, go-vet, go-test, go-test-coverage, go-complexity through Go's parser, eslint, prettier, swiftlint, checkstyle, spotless, java-test and the Vitest run of vitest-coverage-full. cspell spells each whole file, which is both views laid over each other, so its `cspell:` directives still cover the comments. gitignore-why judges whether a comment sits above each entry, which neither view holds alone.


## Performance record

`fitness --json=<file>` also writes the run as JSON: its `start`, `elapsedMs` and `runnerBytes`, and each check's cost, span, `cpuMs` and [tool calls](../../go/pkg/checkkit/exec.go). A file it cannot write fails the run. In GitHub Actions, the job summary adds a check timing table with each check's stage, slowest first. `fitness perf <file>` prints the same times from a kept record.

The shared CI writes this file and the Binary distribution smoke job adds `fitness-release record`. That command prints each release asset's size and the time to install from an empty cache. Release builds run the same job, so each release gets a record per Linux platform.

History is the trail of `fitness-performance-*` workflow artifacts, kept 90 days. Compare runs by downloading them with `gh run download`. A dashboard such as studio-pulse could read the same artifacts later, read-only; nothing in Fitness writes history elsewhere.

## Speed gate

Every run judges afresh. A check fails the run when its result says `reused` or `cached`, or has a verdict but no `start` and `end`. `fitness perf` refuses such a record, and a local command run past `runBudgetMs` fails, while CI only records `runMs`; see [config](../../go/docs/config.md).

The `speed` job of `ci.yml` runs main's `fitness` and each pull request's over every file by turns, `perfRuns` times each. It saves every `--json` report in the `fitness-speed` artifact. The `perf-vs-main` check from fitness-checks then compares the medians, posts the table and fails a check slower than main. Nobody types timing numbers into a pull request.

## Box diagram

`fitness boxes <report.json> <page.html>` draws a `--json` report as one HTML page. The shared CI writes it as `fitness.html` beside `fitness.json`, so each `fitness-performance-*` artifact holds both. To open it, download the artifact from the run's Summary page, or run `gh run download <run-id> --pattern 'fitness-performance-*'`. Then open `fitness.html` in any browser; it needs no network.

Each box is one check, and its area is that check's share of the chosen measure: runtime, binary size, or error lines. A check may print several lines for one problem, so the last counts lines. A green edge means passed and a red edge failed or timed out, and the box says so in words.

Checks with nothing to measure, such as no error lines, sit in a row of equal small boxes below. Hover or focus a box for its numbers, or open the table under the diagram for every value.


## Findings page

`fitness view <check> [--out <file>]` runs one check with `--format=json` and draws its findings as one HTML page. `go/internal/findings` writes it like the box diagram. A finding's `line` through `endLine` is tinted beside its rule and message. A check that set no finding on a file draws nothing.

The check then runs with `--fix` on a copy of the repo's files, so the after view is the real fix. A line diff marks each line the fix deletes red and each it edits amber. A changed line no finding covers joins the finding above it. A file the fix leaves as it was shows before only.

The shared CI's reports action runs it for each check the performance record says failed, and the job summary names each page. Each page lands as `findings/<check>.html` in the reports artifact, and the first five also as their own `fitness-findings-*` artifacts. Given a `github-token`, one PR comment per job, marked `<!-- fitness:findings-pages:<job> -->`, links each page or else the reports. A later run edits it in place, and a run with no page posts none.
