### 2026.12.22.0125

> An adopter knows what an upgrade inside `v1` can never break.

- Docs: the `fitness` doc comment's Stability section lists what breaks only in a major version.
- Docs: that covers commands, flags, exit codes, config keys, the check protocol and the result format.
- Docs: a deprecated command, flag or config key keeps working with a warning until the next major version.
- Docs: the promise covers `go/pkg/checkkit` and no other Go package.
- Docs: the README links the promise.
