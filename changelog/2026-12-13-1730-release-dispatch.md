### 2026.12.13.1730

> Each fitness-runner release opens the go.mod bump in fitness-checks, so no Dependabot timer waits to find it.

- Build: the Release workflow sends `fitness-runner-released` to fitness-checks once the Go module tag is out.
- Build: the dispatch carries the version, and its token reaches only fitness-checks.
- Build: a failed dispatch turns the run red; a hand start of Engine bump in fitness-checks catches up.
