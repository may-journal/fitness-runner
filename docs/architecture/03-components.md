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
| 13  | Each other check, a [fitness-checks](https://github.com/may-journal/fitness-checks) program the installer or the runner put in the checks folder. | Checks ship and version apart from the engine, as [the split ADR](https://github.com/may-journal/fitness-runner/issues/1015) decides. |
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
