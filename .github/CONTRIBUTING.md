# Contributing

Thank you for helping. This page says how to build and test the engine, and how to propose a change.

## Build and test

You need Go, at the version `go/go.mod` names. `make help` lists every command.

- `make build` compiles every program into `go/bin`.
- `make check` runs what CI runs: the format check, `go vet` and the tests.
- `make requirements` builds the candidate and runs every requirement test.
- `make run` runs the fitness suite on this repo.

Turn on the hooks once in your clone, so each commit and push runs the suite. The doc comment of `go/cmd/fitness-install` shows how to download the installer first.

```sh
"$HOME/.local/share/fitness/fitness-install" --version latest -- init
```

## Propose a change

Every pull request closes one approved issue, and the hooks and the pull request checks hold it to that.

1. Open an issue from a template: a Bug for something broken, or an Idea for something new.
2. A maintainer turns an Idea into a Plan, and approves the Plan or the Bug in a comment.
3. Open a pull request that closes it, filled in from the pull request template.

Each pull request adds one entry file under `changelog`, named for the time and the change. A change to what fitness does changes its requirement in `docs/requirements` and the test that proves it in `go/requirements`.

## Conduct and security

Everyone here follows the [code of conduct](CODE_OF_CONDUCT.md). Report a security flaw in private, as the [security policy](SECURITY.md) says.
