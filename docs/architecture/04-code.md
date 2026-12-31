# Code

```mermaid
classDiagram
    class CheckBinary["1 fitness-check-name"] {
        <<abstract>>
        +argv: root, passthrough
        +stdout: JSON result
        +stderr: display output
        +exit: verdict code
    }
    class Describe["2 checkkit.Describe"] {
        +Name
        +Stage
        +ContextInlineArg
    }
    class RunEnv["3 Run environment"] {
        <<abstract>>
        +FITNESS_STAGED_FILES
        +FITNESS_ENABLED_CHECKS
        +FITNESS_CTX_MESSAGE
    }
    class Result["4 checkkit.Result"] {
        +Ok
        +Errors
        +FilesChecked
        +Info
        +Findings
        +Calls
        +UseCases
        +Tests
    }
    class Check["5 checkkit.Check"] {
        +Describe
        +Run
    }
    class resolveChecks["6 resolveChecks(spec string)"]
    class describe["7 describe(checkkit.Program) (checkkit.Describe, string)"]
    class runPool["8 runPool(string, []resolved, []string, []string, stageEnds)"]
    class runOne["9 runOne(string, resolved, stageEnds, []string, []string, watch)"]
    class checkkitMain["10 checkkit.Main(Check)"]
    class renderTable["11 render.Table([]Row, int, Palette)"]
    class Row["12 render.Row"]
    class Palette["13 render.Palette"]
    class Totals["14 render.Totals"]
    class Outcome["15 checkkit.Outcome"] {
        +Code
        +Stdout
        +Stderr
        +SpawnErr
        +Signaled
        +Err
    }

    resolveChecks --> describe : A
    describe --> Describe : B
    resolveChecks --> CheckBinary : C
    runPool --> runOne : D
    runOne --> CheckBinary : E
    runOne --> Result : F
    CheckBinary --> RunEnv : G
    CheckBinary --> checkkitMain : H
    checkkitMain --> Check : I
    Check --> Describe : J
    Check --> Result : K
    renderTable --> Row : L
    renderTable --> Palette : M
    runOne --> Describe : N
    checkkitMain --> Describe : O
    checkkitMain --> Result : P
    Totals --> Row : Q
    runPool --> Describe : R
    class Program["16 checkkit.Program"] {
        +Path
        +Name
        +Command(...string) *exec.Cmd
    }
    resolveChecks --> Program : S
    describe --> Program : T
    runOne --> Program : U
    class Finding["17 checkkit.Finding"] {
        +File
        +Line
        +Rule
        +Message
        +Fix
        +Explain
    }
    Result --> Finding : V
    checkkitMain --> Finding : W
    resolveChecks --> Describe : X
    class Requirement["18 checkkit.Requirement"] {
        +Known() bool
    }
    class Patterns["19 checkkit.Patterns"] {
        +Matches(string) bool
        +ReachedBy([]string) bool
        +Met([]string) bool
    }
    resolveChecks --> Patterns : Y
    Describe --> Requirement : Z
    resolveChecks --> Requirement : AA
    class ConfigKey["20 checkkit.ConfigKey"] {
        +Path
        +Type
        +Default
        +Keys
    }
    Describe --> ConfigKey : BB
    runPool --> Requirement : CC
    class Call["21 checkkit.Call"] {
        +Command
        +Ms
        +ProcessorMs
    }
    Result --> Call : DD
    checkkitMain --> Call : EE
    class TestRun["22 checkkit.TestRun"] {
        +Name
        +Ms
        +UseCases
    }
    Result --> TestRun : II
    checkkitMain --> TestRun : JJ
    class Post["23 checkkit.Post"] {
        +Repo
        +Title
        +Text
        +Unread
    }
    CheckBinary --> Post : KK
    resolveChecks --> Check : FF
    runPool --> Program : GG
    runPool --> Result : HH

    style CheckBinary fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Describe fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style RunEnv fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Result fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Check fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style resolveChecks fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style describe fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style runPool fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style runOne fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style checkkitMain fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style renderTable fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Row fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Palette fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Totals fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Outcome fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Program fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Finding fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Requirement fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Patterns fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style ConfigKey fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Post fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Call fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style TestRun fill:#6d28d9,stroke:#4c1d95,color:#ffffff
```

```mermaid
classDiagram
    class Example {
        +property
        +method()
    }
    class Parent
    class Child
    Parent <|-- Child : inherits
    Parent --> Child : uses

    style Example fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Parent fill:#6d28d9,stroke:#4c1d95,color:#ffffff
    style Child fill:#6d28d9,stroke:#4c1d95,color:#ffffff
```

Numbers on classes and letters on relationships match the callout table.

| #   | Description | Why |
| --- | ----------- | --- |
| 1   | The check contract: `fitness-check-name --root dir [args…]`, JSON result on stdout. | Every check is one program name; `local-branch` shares the fitness binary. |
| 2   | Metadata a check prints for `--describe`, in [checkkit.go](../../go/pkg/checkkit/checkkit.go): name, stage, context-inline argument. | The runner discovers capabilities with a handshake, not a registry. |
| 3   | Environment the runner exports before dispatch. | Checks stay stateless; context flows one way. |
| 4   | `{Ok, Errors, FilesChecked, Info, Findings, Calls, UseCases, Tests}`, in [checkkit.go](../../go/pkg/checkkit/checkkit.go): emitted by the check, parsed by the runner. | Aggregated into the results table. |
| 5   | One check in [checkkit.go](../../go/pkg/checkkit/checkkit.go): its metadata and its run function. | A check binary is one value handed to the scaffolding. |
| 6   | Builds the ordered check list in [main.go](../../go/cmd/fitness/main.go): the CLI name, else every check in `allChecks`, read from the language module registry. | Single source for which checks run. |
| 7   | Runs `binary --describe` for up to two seconds, then once more for up to ten, and kills its group past that, in [main.go](../../go/cmd/fitness/main.go). A failure becomes an info note. | A check that ignores the flag cannot hang resolution. |
| 8   | Bounded goroutine pool in [main.go](../../go/cmd/fitness/main.go), starting the test runners first, timing each stage's total, and collecting outcomes by catalog index. | Parallel execution with strictly ordered rendering afterwards. |
| 9   | Execs one check with `exec.Command` + Setpgid, in [main.go](../../go/cmd/fitness/main.go); once its stage's total runs out, it sends TERM then KILL to the group. | A hung check's whole child tree dies within the 60s fast total. |
| 10  | Main scaffolding in [checkkit.go](../../go/pkg/checkkit/checkkit.go): flag parsing, describe, result emission. | Checks implement one Run function; the protocol lives once. |
| 11  | Renders rows into the bordered table with the totals line, in [render.go](../../go/pkg/render/render.go). | Deterministic output regardless of completion order. |
| 12  | One rendered result, in [render.go](../../go/pkg/render/render.go). | The runner turns each outcome into one row. |
| 13  | The escape codes, in [render.go](../../go/pkg/render/render.go); the zero value prints no color. | Piped output stays plain. |
| 14  | The pass, failure and info counts, in [render.go](../../go/pkg/render/render.go). | Info rows never count as failures. |
| 15  | One tool run's exit code, output, start error and signal, in [exec.go](../../go/pkg/checkkit/exec.go). | A check tells a broken environment from a tool's verdict. |
| 16  | How to start one check, in [binary.go](../../go/pkg/checkkit/binary.go): the file to exec and the program name it starts under. | `local-branch` runs from the fitness file; each installed check is its own file. |
| 17  | One problem a check found, in [checkkit.go](../../go/pkg/checkkit/checkkit.go): file, line, rule, fix and explain command. | An agent acts on it without parsing prose. |
| 18  | Something a check needs beyond its documents, in [applies.go](../../go/pkg/checkkit/applies.go): repo, diff, history, github or network. | A run that lacks one skips the check and says why. |
| 19  | A check's compiled `files`, `exclude` and `needs` patterns, in [applies.go](../../go/pkg/checkkit/applies.go). | The engine sees which files reach a check without running it. |
| 20  | One `.fitnessrc.json` key a check reads, in [checkkit.go](../../go/pkg/checkkit/checkkit.go): path, type, default and its own keys. | The engine's schema and settings follow the check. |
| 21  | One tool call a check made, in [exec.go](../../go/pkg/checkkit/exec.go): command, wall time and CPU. | A check is judged on its own work, not the tools it waits on. |
| 22  | One test a test runner ran, in [tests.go](../../go/pkg/checkkit/tests.go): name, time and use cases. | Each test has its own time budget, so a slow one is named. |
| 23  | One GitHub post, in [documents.go](../../go/pkg/checkkit/documents.go): its repo, title and text. | A check judges a post by where it goes, before it goes out. |
| A   | Resolution asks each resolved binary to describe itself, all side by side. | Stages and inline args ride the same handshake. |
| B   | Describe output parsed as JSON. | Stdlib all the way down. |
| C   | Each name resolves to a `fitness-check-<name>` program, beside the runner or built in. | The program name is the contract. |
| D   | The pool starts every check at once, with no slot limit. | A run takes as long as its slowest check. |
| E   | The wrapper invokes the binary with cwd = root and the context env. | Check encapsulates its own tool calls. |
| F   | The last non-empty stdout line parses as the Result; a crash or exit other than 0 or 1 becomes info, and a stop at a total fails. | Stray tool noise ahead of the JSON is tolerated. |
| G   | Binaries read context from the environment via checkkit accessors. | No IPC; plain env vars work everywhere. |
| H   | Every check delegates to `checkkit.Main`; `checks.go` links the `Main` of `local-branch`, the engine's one check. | One protocol implementation, shared by every check. |
| I   | The scaffolding runs the check it is given. | One entry point per check. |
| J   | A check carries its describe metadata. | The handshake answer lives beside the run function. |
| K   | The run function returns the Result the scaffolding emits. | Uniform shapes, always non-nil error arrays. |
| L   | The renderer reads collected rows in catalog order. | Single summary per invocation. |
| M   | The renderer colors through the palette it is given. | Color decisions stay with the caller. |
| N   | The wrapper reads the check's stage from its metadata. | The stage rides the describe handshake. |
| O   | The scaffolding answers `--describe` with the check's metadata. | Resolution needs no registry. |
| P   | The scaffolding emits the Result the run returns, or info for a panic or error. | One JSON line per run. |
| Q   | The tally adds each row by its status. | One place decides what counts. |
| R   | The pool reads the stage each check declares to order its starts and time its stage's total. | A test runner never waits behind quick checks. |
| S   | Each name resolves to a local check, the runner itself started as `fitness-check-local-branch`, or an installed program. | The engine judges `local-branch` even where a program declares it. |
| T   | The handshake starts the check the same way its run does. | One way to start a check. |
| U   | The wrapper starts the check under its program name. | The fitness binary dispatches `local-branch` on its program name. |
| V   | A result may repeat its errors as findings. | Error lines stay for older readers. |
| W   | The scaffolding points each finding at its check's explain command. | A check never spells its own name twice. |
| X   | Resolution judges a local check's `minFitness`, and fills the name, scope and summary a folder check's handshake leaves out. | A folder check may skip the handshake. |
| Y   | Resolution compiles each check's patterns, and they decide whether the run reaches it. | A check no file reaches never starts. |
| Z   | A check's metadata lists its requirements as typed values. | A misspelled requirement fails to build, and an unknown one skips the check. |
| AA  | Resolution maps a check's deprecated scope onto its requirements, as scope `github` requires `github`. | Old checks keep their meaning under the new fields. |
| BB  | A check's metadata lists the config keys it reads. | One check owns each key. |
| CC  | The pool starts the checks that require GitHub or the network first. | They wait on an answer and use no core, so the run never ends late for them. |
| DD  | A result lists the tool calls its check made. | The runner takes the calls' CPU out of the check's own. |
| EE  | The scaffolding adds each tool call `Exec` recorded to the Result. | A check never lists its own calls. |
| FF  | Resolution reads a bundled check's metadata from its bundle's index, which the bundle took from each check. | A bundle's checks need no handshake. |
| GG  | The pool groups the checks one bundle program starts, so they share its process. | One process starts for many checks. |
| HH  | A bundle's process replies with each check's Result as it ends. | A crash leaves only its own check without a result. |
| II  | A test runner's result lists the tests it ran. | The runner judges each test's time, not the suite's. |
| JJ  | The scaffolding adds each test that a tool's output times to the Result. | A test runner never parses times itself. |
| KK  | A check that declares `PostPath` decodes the post it is handed. | The Claude hook and GitHub Actions hand over the same type. |
