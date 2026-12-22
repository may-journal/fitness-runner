# Security policy

## Report a flaw in private

Please do not open a public issue for a security flaw.

Report it through GitHub's private reporting instead: open the [Security tab](https://github.com/may-journal/fitness-runner/security) and choose "Report a vulnerability", or go straight to [a new advisory](https://github.com/may-journal/fitness-runner/security/advisories/new).

Say what you found, how to reproduce it, and which release you ran. The installer prints it on a line that starts `fitness: version=`. We answer in the advisory.

## Versions that get fixes

Every release is cut from `main`, so a fix ships only in the next release of the current major version, `v1`. No release is ever cut for an older line.

- Say a flaw is found while 1.94.0 is the newest release.
  - The fix ships in the next release, such as 1.94.1, or 1.95.0 if a feature ships with it.
  - Someone on 1.94.0 gets it by moving to that release.
  - Someone on 1.2.0 gets it the same way: by moving to that release. No 1.2.1 is ever cut.
- How a repo picks up the fix depends on how it names its version.
  - A workflow that uses `may-journal/fitness-runner@v1` gets it on its next run, since the `v1` tag moves to each new release.
  - A hook or machine that runs the installer with `--version latest` gets it on its next run.
  - Anything that names an exact version, such as `--version v1.2.0`, keeps the flaw until someone changes that version.

## Threat model

This section describes the code and workflows on `main`: which code fitness runs, with which rights, and which secrets each workflow receives.

### Checks run with your rights

Fitness runs every check as a plain child process of the `fitness` command. There is no sandbox, no network block and no separate user.

- A check gets the caller's whole environment, minus a few variables fitness sets itself.
- `runOne` in `go/cmd/fitness/main.go` builds that environment from `os.Environ`.
- Any token in that environment, such as `GH_TOKEN`, reaches every check.
- Built-in checks run from the `fitness` binary itself.
- Bundled checks run from the bundle a repo names under its `bundles` key, as `go/cmd/fitness/bundled.go` starts them.
- A repo's own checks run from its `fitness` folder.
- Fitness builds a repo's own Go check from the repo's source, in `go/pkg/repocheck/build.go`.

So running fitness on a checkout runs code from that checkout. Treat it like running the repo's tests: run it only on code you would build.

### Workflow events and secrets

The workflows hold three secrets.

- `AUTOMATION_APP_ID` and `AUTOMATION_APP_KEY` mint a one hour token for the automation App.
- `APPROVER_TOKEN` is the approver's long lived token, described below.

GitHub gives no secrets to a `pull_request` run from a fork, and its token there can only read. Pushing a branch to this repo takes write access, and such a branch runs its own workflow files. So the rule below guards against outsiders, not against people with write access.

#### Jobs that build pull request code get no secret

`router.yml` states the rule: a job given a secret never builds a pull request's code. These jobs build the pull request's head, or the event's commit.

- `ci.yml`, jobs `fitness` and `speed`: a push to `main` or a pull request into it.
- `distribution.yml`: a pull request, or a push to `main`.
- `pr-check.yml` and `fitness-suite.yml`: a pull request.
- `router.yml`, jobs `issue-check`, `close-check` and `comment-check`: issue, comment and review events.
- `router.yml`, job `org-fitness`: a pull request stacked on a branch other than `main`.

Their token can at most read contents and write to issues and pull requests, such as comments. In a private repo, its own branches run on the self hosted `fitness` runner group. A fork's pull request stays on a GitHub hosted runner.

#### Jobs that get a secret build no pull request code

- `router.yml`, job `auto-merge`, and `auto-merge.yml`: a pull request made ready, approved or pushed. App secrets.
- `router.yml`, job `dependabot-pr`: a pull request Dependabot opened. It checks out the base branch. App secrets.
- `router.yml`, job `dependabot-approve`: the same pull requests. App secrets and `APPROVER_TOKEN`.
- `ci.yml`, jobs `tag-release` and `release-please`: a push to `main`, which builds `main` itself. App secrets.
- `ci.yml`, job `release-approve`, through `release-approve.yml`: after the release pull request updates. `APPROVER_TOKEN`.
- `release.yml`, job `release`: a pushed `vX.Y.Z` tag. App secrets. It builds nothing.
- `release.yml`, job `attest`: the same tag. No secret, only the right to sign the release files. It builds nothing.

`release.yml` publishes only files that a release pull request run on this repo's own `release-please--` branch built and tested. The other jobs take fitness from the released `v1` bundle, through `.github/actions/fitness-ci`. If that bundle lacks the tool, the action builds it from the workflow's own checkout, never from the pull request.

### The approver token

`APPROVER_TOKEN` is a token of a machine user with write access. A bot cannot approve its own pull request, and only a writer's approval counts, so the App cannot do this job. The workflows use it for two things only, in `go/cmd/fitness-ci/approve.go`.

- `tokenLogin` reads the token's login and checks that it can see the repo.
- `approvePR` approves a pull request at the commit that was checked.
- It approves a release pull request the App opened whose files are all release files.
- It approves a dev dependency bump in `package.json` that keeps each major version.
- It approves an engine bump the App opened, with every commit signed by GitHub.
- It approves a pull request Dependabot opened, holding only Dependabot's and the App's commits.
- It approves only once every other check on the pull request is green.

The run's own token reads the pull request, its files and its checks, so the approver token needs only pull request access. Fitness does not limit the token itself: anyone who holds it can approve any pull request in the repos it reaches. Keep it as an org secret, give it only the repos that need it, and set an expiry.
