# Development

```bash
cd go
mkdir -p bin && go build -o bin ./cmd/...   # compile fitness, which holds every check
go test ./...
cd .. && go/bin/fitness     # run the suite on this repo
```

After cloning, point Git at this repo's hooks once. Pre-commit builds the toolchain and runs the suite. Commit-msg validates through the `semantic-commit` check:

```bash
git config core.hooksPath githooks
```

The spell-check dictionaries under [internal/spell/dict](https://github.com/may-journal/fitness-checks/blob/main/internal/spell/dict) are frozen, committed data (provenance in each file header). A Go regeneration tool that fetches dictionary sources directly is deferred to a later milestone.

See [docs/architecture-index.md](architecture-index.md) for the C4 model ([docs/architecture/](architecture/)). Every check but `local-branch` is its own program in [fitness-checks](https://github.com/may-journal/fitness-checks); `go/cmd/fitness-check-local-branch` holds the one the engine judges.

## Comparing two builds

Before any check starts, a run builds a code view and a comment view of each file and shares them. `sh scripts/views-digest.sh <fitness binary> <work tree>` prints the hash of that pack and its index. Run it with two builds on one tree; equal hashes mean both hand the checks the same bytes.

`sh scripts/edit-hook-time.sh <fitness binary> <checks folder>` times the Claude Code edit hook on one new Markdown file in a temporary repo. Each run gets a new cache folder, as requirement 0005.7 gives it, and `KEEP_CACHE=1` shares one. The checks folder is the one `sh tests/install-checks.sh` prints.

## Timing reused passes

`sh scripts/reuse-cases.sh <fitness binary> <checks folder> <work tree> [out folder] [rounds]` times `fitness --all` in a clone of the work tree. It runs cold, warm, and warm after one Markdown edit and one code edit, and prints how many checks each run started. Given an out folder per build, `diff -r` on the two folders shows whether the builds report the same.

`sh scripts/bench-runs.sh <base fitness> <new fitness> <checks folder> <work tree> [runs] [cases]` compares two builds with hyperfine. The two take turns, one run each, over the cold, warm, Markdown edit, code edit and edit hook cases. It prints each build's median wall time, median processor time, runs and load average. Compare processor time on a busy machine, since load moves it far less.

`sh scripts/report-diff.sh <base fitness> <new fitness> <work tree>` runs `fitness --all` with both builds and prints `same` when their reports match once times are masked. It runs the new build twice, so the last run reuses saved passes, and prints each run's wall time and peak memory.

## Generated docs

People edit the runner's docs as Markdown in [go/docs](../go/docs), which the binary embeds. That holds the topics, the llms page, and the rule of `local-branch`. Only the code's own facts are generated, by one command: `go -C go generate ./cmd/fitness`.

It writes the command line into `fitness`. It fills the marked regions that list the commands, the checks the engine runs itself, the topics and the config keys. Those regions sit in the llms page, the README and `docs/checks.md`, and `llms.txt` copies the llms page.

Edit the Markdown or the usage comment, never a generated region. The local [generated check](../fitness/generated/README.md) fails a generated file that is stale or edited by hand. Each subcommand needs a `//fitness:usage` line in its comment, which `fitness --help` prints, or generation fails. Two tests of requirement 0003.7 fail on a stale region, or on a subcommand or config key without a section.

## Requirement tests

`make requirements` builds the candidate for this host's platform only, then runs the requirement tests against it. Release and CI builds keep all four platforms.

Three helpers in [traps_test.go](../go/requirements/traps_test.go) stage what hangs a real machine, so a test proves fitness still ends:

- `promptingTools` puts a `git` and `ssh` on `PATH` that wait for a password, or fail at once under `GIT_TERMINAL_PROMPT=0` or `BatchMode=yes`.
- `silentListener` accepts connections and never answers, as a proxy that drops traffic does. Use its URL as `HTTPS_PROXY` or as a registry.
- `generatedTree` commits a temporary repo with as many tracked files as a test asks for. Nothing it writes lands in this repo.

CI splits the tests over two `requirements` jobs per platform with [tests/requirements-shard.sh](../tests/requirements-shard.sh). `sh tests/requirements-shard.sh 1 2` runs the first half against the candidate in `FITNESS_INSTALL`.

### Large trees

To time every check on large trees, run `FITNESS_TREE_SIZES=10000,100000,500000 sh tests/requirements.sh -run 'Test0001_14$' -v -timeout 90m`. Its `timesTrees` helper times an unscoped run on each size's `generatedTree`, logging milliseconds per check. It then times a commit editing one test file and one editing one product file. Each commit logs its `duplicate-code`, `requirements` and six `architecture-*` rows.

`generatedTree` stages a tree in one `update-index` call and writes it with `checkout-index`, so 500,000 files take seconds.

## Skills

Each skill is a folder under [skills](../skills) with a `SKILL.md`, named for its topic, as [ADR 0011](https://github.com/may-journal/fitness-runner/issues/863) decides. The [fitness skill](../skills/fitness/SKILL.md) teaches how to read any failing check, so no check has a skill of its own. Release bundles carry every skill, and `fitness-install --link-skills <folder>` links each into an agent's skills folder; run it again after an upgrade. `fitness-install --claude-settings <file>` adds the fitness skill's hooks to a Claude Code settings file.

A skill links the docs that hold the rules and copies none of them.
