# User Journey

## Legend

```mermaid
flowchart TB
    subgraph types["Node types"]
        persona((1 Persona)):::persona
        screen[2 Screen]:::screen
        action(3 Action):::action
        system[(4 System)]:::system
        blocked[5 Blocked]:::blocked
    end

    classDef persona fill:#eef2ff,stroke:#6366f1,color:#312e81,stroke-width:2px
    classDef screen fill:#f8fafc,stroke:#64748b,color:#1e293b,stroke-width:2px
    classDef action fill:#fff7ed,stroke:#f97316,color:#9a3412,stroke-width:2px
    classDef system fill:#ecfdf5,stroke:#10b981,color:#064e3b,stroke-width:2px
    classDef blocked fill:#fef2f2,stroke:#ef4444,color:#991b1b,stroke-width:2px

    style types fill:#ffffff,stroke:#e2e8f0,color:#475569,stroke-width:1px
```

Numbers match the callout table. "Screen" is what the person reads: terminal output or a GitHub page.

| #   | Description | Why                                                        |
| --- | ----------- | ---------------------------------------------------------- |
| 1   | Persona     | Developer or AI agent: same CLI, same exit-code contract. |
| 2   | Screen      | What the person reads in the terminal or on GitHub.        |
| 3   | Action      | A command, edit or post the person makes.                  |
| 4   | System      | A step fitness, a hook or a workflow takes for them.       |
| 5   | Blocked     | A red result that stops the person until they fix it.      |

## Journey

Each node is one whole requirement doc, named with its ID; the groups are the phases a user moves through. The `architecture-journey` check reads those IDs.

```mermaid
flowchart TB
    dev((1 Developer or agent)):::persona

    subgraph setup["Set up"]
        install(2 Install and update fitness<br/>Req 0001):::action
        follow[(32 Keep installed hooks working<br/>Req 1506)]:::system
        checks[(3 Get the checks a run needs<br/>Req 0002)]:::system
        configure(4 Choose and configure checks<br/>Req 0004, 1397):::action
        packages[(12 Judge each package<br/>Req 0010)]:::system
        bundles[(22 Run checks from a bundle<br/>Req 0020)]:::system
        single[(23 Download checks as one bundle<br/>Req 0021)]:::system
        adopt(26 Adopt fitness in another org<br/>Req 1391):::action
    end

    subgraph daily["Daily work"]
        run(5 Run checks and read results<br/>Req 0003):::action
        red[6 Red result names the fix<br/>Req 0003]:::blocked
        guard[(7 Guard commits and pushes<br/>Req 0005)]:::system
        judge[(8 Judge text before and after it posts<br/>Req 0006)]:::system
        cases[(11 Read test cases<br/>Req 0009)]:::system
        targets[(13 Give targets to checks<br/>Req 0011)]:::system
        speed[(14 Hold the speed rules<br/>Req 0012)]:::system
        view[15 Draw findings before and after fix<br/>Req 0013]:::screen
        relations[(16 Relate code by its names<br/>Req 0014)]:::system
        cost[20 Show what fitness costs<br/>Req 0018]:::screen
        share(31 Share a repo's own check<br/>Req 1480):::action
        template[(25 Hold docs to their template<br/>Req 0022)]:::system
    end

    subgraph github["On GitHub"]
        actions[(9 Run fitness on GitHub<br/>Req 0007)]:::system
        release[(10 Release fitness<br/>Req 0008)]:::system
        stacked[(17 Check a stacked PR<br/>Req 0015)]:::system
        minute[(18 Publish a release in a minute<br/>Req 0016)]:::system
        shards[(19 Deal requirement shards by time<br/>Req 0017)]:::system
        bugs[21 Score fitness against past bugs<br/>Req 0019]:::screen
        router[(24 Route each event<br/>Req 0177)]:::system
        proven[(27 Prove who published a release<br/>Req 0023)]:::system
        pages[28 Keep PR pages<br/>Req 0178]:::screen
        notes[(29 Comment only to answer a person<br/>Req 0179)]:::system
        published[30 Publish findings per commit<br/>Req 0180]:::screen
    end

    dev --> install
    install --> run
    run -->|A| checks
    checks --> run
    run -->|B| red
    red -->|C| configure
    configure --> run
    red -->|D| run
    run -->|E| guard
    guard -->|F| red
    guard -->|G| judge
    judge -->|H| actions
    actions -->|I| release
    release -->|J| install
    run -->|K| cases
    cases --> run
    configure -->|L| packages
    packages --> run
    guard -->|M| targets
    targets -->|N| red
    run -->|O| speed
    speed --> red
    red -->|P| view
    view --> run
    run -->|Q| relations
    relations --> run
    actions -->|R| stacked
    stacked --> red
    release -->|S| minute
    minute --> proven
    proven --> install
    release -->|T| shards
    shards --> release
    guard -->|U| cost
    cost --> configure
    release -->|V| bugs
    bugs --> configure
    checks -->|W| bundles
    bundles --> run
    checks -->|X| single
    single --> run
    judge -->|Y| router
    router --> actions
    run -->|Z| template
    template --> red
    dev -->|AA| adopt
    adopt --> install
    judge -->|BB| pages
    pages --> run
    pages -->|CC| notes
    notes --> red
    actions -->|DD| published
    published --> run
    configure -->|EE| share
    share --> judge
    guard -->|FF| follow
    follow --> judge

    classDef persona fill:#eef2ff,stroke:#6366f1,color:#312e81,stroke-width:2px
    classDef screen fill:#f8fafc,stroke:#64748b,color:#1e293b,stroke-width:2px
    classDef action fill:#fff7ed,stroke:#f97316,color:#9a3412,stroke-width:2px
    classDef system fill:#ecfdf5,stroke:#10b981,color:#064e3b,stroke-width:2px
    classDef blocked fill:#fef2f2,stroke:#ef4444,color:#991b1b,stroke-width:2px

    style setup fill:#ffffff,stroke:#e2e8f0,color:#475569,stroke-width:1px
    style daily fill:#ffffff,stroke:#e2e8f0,color:#475569,stroke-width:1px
    style github fill:#ffffff,stroke:#e2e8f0,color:#475569,stroke-width:1px
```

Numbers match the callout table. System context: [01-system-context.md](01-system-context.md). Components: [03-components.md](03-components.md). Code: [04-code.md](04-code.md).

| #   | Description                                                   | Type      | Why                                                                |
| --- | ------------------------------------------------------------- | --------- | ------------------------------------------------------------------ |
| 1   | Developer or AI agent.                                        | Persona   | Same CLI for a person and an agent; no agent-only path.            |
| 2   | `fitness-install`, its skills and Claude settings.            | Action    | One installer gives the verified release asked for, or the latest. |
| 3   | The repo's pinned checks, downloaded lazily or from cache.    | System    | Each run uses the checks the repo pinned, even offline.            |
| 4   | Settings, repo-local checks and `fitness config`.             | Action    | A repo tunes its checks while the org bar stays whole.             |
| 5   | `fitness` on the repo, a folder or a text.                    | Action    | The most common entry point; the exit code says if the bar holds.  |
| 6   | A failing check's findings.                                   | Blocked   | Each finding names the file, the line and the fix.                 |
| 7   | Git hooks, the push gate and the Claude hook.                 | System    | Red work stops on the machine, before review.                      |
| 8   | Drafts judged before they post, and one verdict on GitHub.    | System    | Text is held to rules like code.                                   |
| 9   | Shared workflows, issue upkeep and Auto-merge.                | System    | Every change is judged, and a ready PR merges with no hand click.  |
| 10  | A tagged release from `version.txt` with checked archives.    | System    | Users install a release whose files and notes match the repo.      |
| 11  | Each case a requirement test runs, shared with the checks.    | System    | A requirement step ties to the case that proves it.                |
| 12  | The `packages` setting naming a monorepo's package folders.   | System    | Every check gets the package roots from one setting.               |
| 13  | Bash commands and issue titles handed to the checks they name. | System  | A rule lives in a check, and the runner only routes its input.     |
| 14  | Each check and test's budget, the reuse proof and the CI speed reports.     | System    | Every run judges afresh, fast, and no PR is slower than main.      |
| 15  | A failed check's findings page, from `fitness view` or CI.    | Screen    | Each flagged line sits beside its rule and the fix that cuts it.   |
| 16  | The code view each name in the code reaches.                  | System    | A use ties to the declaration it means, even a nested one.         |
| 17  | `pr-check` asking GitHub about a PR that says it is stacked.  | System    | A stacked PR sits in a native stack, so it merges in order.        |
| 18  | A tag at the merge that publishes what the release PR built.  | System    | A fix reaches every repo within a minute of its release merging.   |
| 19  | CI requirement shards dealt by each test's recorded seconds.  | System    | Both shards finish together, so a release waits on neither.        |
| 20  | The hook log and `fitness hook-cost`, pricing each block.     | Screen    | Each block shows its tokens and time, so a costly check is seen.   |
| 21  | `scripts/bug-set.sh` scoring a release on verified past bugs. | Screen    | Each check shows the real bugs it would have stopped.              |
| 22  | A bundle a repo names, run in one process.                    | System    | One download and one process serve many checks.                    |
| 23  | Fitness's own checks, downloaded as one bundle.             | System    | One verified download and one process serve every check.           |
| 24  | `router.yml`, called by a repo's one caller workflow.         | System    | Each event starts only the checks it needs.                        |
| 25  | The shared reader of a doc's sections, used by `doc-template`. | System  | Each fact stays in the place that owns it.                         |
| 26  | An org's own source settings, from its org variables.         | Action    | Another org runs its own builds with nothing of ours to patch.     |
| 27  | An attest job that signs each published file before installs run it. | System | A swapped download never runs, since GitHub proves its publisher. |
| 28  | A PR's own pages, its status from the router too.           | Screen    | A reviewer reads one current page, not a trail of comments.        |
| 29  | The hook and `comment-check` on an agent's PR comment.       | System    | A PR's conversation holds what people say and the answers to them. |
| 30  | A commit's findings and eval scores on its PR.                | Screen    | A reviewer opens them with no zip to download.                     |
| 31  | `fitness share`, through a fork the main branch names.        | Action    | A check one repo wrote reaches every repo, once a person says yes. |
| 32  | A commit that moves the installed Claude hooks to its release. | System    | A new rule reaches Claude without another install.                 |
| A   | The run needs checks it has not cached.                       | Connector | Only the checks the input reaches download.                        |
| B   | A check is red.                                               | Connector | The person sees what broke.                                        |
| C   | The check does not fit the repo.                              | Connector | The repo tunes its checks instead of ignoring red.                 |
| D   | Fix the code and run again.                                   | Connector | Fix the code, never the check.                                     |
| E   | Every check is green; commit and push.                        | Connector | Green work moves on.                                               |
| F   | A hook refuses the commit or push.                            | Connector | The refusal shows the same red rows as a run.                      |
| G   | The push goes through; the PR body and comments are drafted.  | Connector | Text meets the rules before anyone reads it.                       |
| H   | Every verdict passes.                                         | Connector | GitHub takes over the judging.                                     |
| I   | Merged fitness changes reach a release PR.                    | Connector | Every merge ships in the next release.                             |
| J   | The next install fetches the new release.                     | Connector | The loop closes: a release reaches every repo.                     |
| K   | A check of the repo's own reads the tests.                    | Connector | It judges each step against the case named for it.                 |
| L   | The repo is a monorepo of separate packages.                  | Connector | Each package is judged on its own docs and tests.                  |
| M   | Claude runs a command, or an issue is filed.                  | Connector | Commands and titles meet checks too, not only files.               |
| N   | A declaring check fails it.                                   | Connector | The finding says why and what to do next.                          |
| O   | A run is slow, reuses a result or a PR is slower than main.   | Connector | Nobody hand-types timing numbers; the runner judges speed itself.  |
| P   | A red check set findings on a file.                           | Connector | The page draws them, so nobody draws them by hand.                 |
| Q   | A check of the repo's own reads the code's relations.         | Connector | It judges what each name reaches, not only the text.               |
| R   | A PR says it is stacked.                                      | Connector | GitHub's native stacks bear the claim out, or the PR fails.        |
| S   | A release PR merges.                                          | Connector | Its tag publishes the files its PR tested, with no rebuild.        |
| T   | A release runs the requirement tests.                         | Connector | Recorded seconds keep the shards even as tests grow.              |
| U   | A Claude session with blocks ends.                            | Connector | Its log prices each block, so the repo can tune the check.         |
| V   | A fitness release is scored on the repo's past bugs.          | Connector | A check that stops no bug is seen, so the repo can tune it.        |
| W   | The repo names a bundle of checks.                            | Connector | Its checks download as one file and start as one process.          |
| X   | The release index lists a bundle of the checks.               | Connector | Every install and run downloads it once, not each check.          |
| Y   | An issue, comment or pull request event reaches the repo.     | Connector | One caller hands every event to the router.                        |
| Z   | A doc holds a section its template lacks.                     | Connector | The refusal names the line, so nobody adds freeform pages.         |
| AA  | The developer works in another org.                           | Connector | Its settings point every install at its own repos.                 |
| BB  | A PR's state changes on GitHub.                              | Connector | Its status replaces the last one, so nobody reads an old state.    |
| CC  | An agent comments on a PR and no person spoke last.         | Connector | The refusal says to use the review thread or the PR body.         |
| DD  | A fitness job on a PR sets findings.                         | Connector | The page is tied to the commit judged, so it never misleads.       |
| EE  | A check of the repo's own suits every repo.                   | Connector | The rule is written once and shared, not copied.                   |
| FF  | A commit runs a newer release than the Claude hooks do.       | Connector | The hooks and the commit enforce the same rules.                  |
