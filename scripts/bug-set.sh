#!/bin/sh
# Builds a bug set from a repo's merged fix and revert PRs, and scores a
# fitness build against it.

# Usage: sh scripts/bug-set.sh qualify [--repo=<owner/name>] [--root=<repo>]
#        sh scripts/bug-set.sh build [--root=<repo>] --set=<file> [--ref=<branch>]
#        sh scripts/bug-set.sh mark [--root=<repo>] --set=<file> < verdicts
#        sh scripts/bug-set.sh score [--root=<repo>] --set=<file> [--fitness=<binary>] [--label=<version>]
#                                    --out=<file> [--test=<command>] [--timeout=<duration>]
#                                    [-- <fitness args>]
#        sh scripts/bug-set.sh rollup <score file>...
#        sh scripts/bug-set.sh publish --pr=<link> --commit=<full ID> <score file>...

# qualify counts a repo's fix and revert PRs and fails below the 20 a bug set needs.
#        --repo=<owner/name> counts in a clone with no file contents, --root=<clone> in a local one.

# build  pairs each merged fix or revert PR with its causing PR as a candidate in the file --set names.
#        --set is required for every subcommand, and nobody commits the file: it is output.
#        A fix title starts fix:, fix(scope):, revert: or Revert " and ends (#N).

# build  finds a revert's cause in the commit it names, and any other's by git blame.
#        --ref names a branch, else origin/main or HEAD; reruns keep marked pairs.

# mark   reads one verdict per stdin line, tab-separated: fix PR number, verified or dropped,
#        a different causing commit or nothing, and a note.

# score  runs fitness on the files each verified cause changed, at the cause and at its parent.
#        It runs the fix's own tests at the cause too, and writes the result to --out, which score needs.

# score  flags: --label names the build, --test runs a shell command instead of go test.
#        --timeout bounds each run (10m), --jobs sets pairs scored at once (4), and arguments after -- go to fitness.

# rollup prints the score files it names summed per check, naming no repo, PR or commit.
#        It refuses files of another version or of more than one fitness build.

# publish shows that rollup on the pull request --pr links, as its eval-scores artifact.
#        --commit is the commit whose fitness build was scored; a repo without artifacts gets a comment.

# Run it from a fitness-runner checkout with --root at the repo. It writes --set and --out
# wherever they name, and no repo commits either file.

# The Go types in go/cmd/fitness-bugs document the fields of both files.
# A repo turns its bug set off by setting bugSet.enabled to false in .fitnessrc.json.

# It builds go/cmd/fitness-bugs from this checkout into go/bin and runs it in
# the folder it was started in, so it needs Go. Each run renames its own
# build into place, so no run starts a binary another is still writing.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
bin="$here/go/bin/fitness-bugs"
go -C "$here/go" build -o "$bin.$$" ./cmd/fitness-bugs
mv -f "$bin.$$" "$bin"
exec "$bin" "$@"
