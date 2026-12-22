# fitness-install

Installs a pinned release and runs Fitness without compiling consumer code.

## Example

```sh
gh attestation verify fitness-install-1.95.0-linux-amd64 --repo may-journal/fitness-runner --cert-identity-regex '^https://github\.com/may-journal/fitness-runner/\.github/workflows/release\.yml@refs/tags/v' --deny-self-hosted-runners
```
