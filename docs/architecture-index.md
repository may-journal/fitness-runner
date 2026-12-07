# Architecture

C4 model for fitness-runner. Read [architecture/](architecture/) in order: system context, then containers, components, and code.

| Level          | Doc                                                                    |
| -------------- | ---------------------------------------------------------------------- |
| System context | [architecture/01-system-context.md](architecture/01-system-context.md) |
| Containers     | [architecture/02-containers.md](architecture/02-containers.md)         |
| Components     | [architecture/03-components.md](architecture/03-components.md)         |
| Code           | [architecture/04-code.md](architecture/04-code.md)                     |

## How the runner works

| Topic          | Doc                                                                    |
| -------------- | ---------------------------------------------------------------------- |
| Checks         | [architecture/checks.md](architecture/checks.md)                       |
| Local checks   | [architecture/local-checks.md](architecture/local-checks.md)           |
| CI             | [architecture/ci.md](architecture/ci.md)                               |
| Distribution   | [architecture/distribution.md](architecture/distribution.md)           |
| Development    | [architecture/development.md](architecture/development.md)             |

## Decisions and research

Architecture decisions live in `ADR` issues, each one in force linked from the `fitness/adr-NNNN/` check that keeps it. [ADR 0003: Native GitHub workflow feedback](https://github.com/may-journal/fitness-runner/issues/855) sets the reporting contract for every workflow. Research lives in `Research` issues, such as the [Wardley maps](https://github.com/may-journal/fitness-runner/issues/1181), the [competition](https://github.com/may-journal/fitness-runner/issues/1180) and the [prose study](https://github.com/may-journal/fitness-runner/issues/1179) behind the `text-readability` check. Implementation history lives in `Plan` issues.
