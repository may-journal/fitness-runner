#!/bin/sh
# Builds a bug set from a repo's merged fix and revert PRs, and scores a
# fitness build against it.

# Usage: sh scripts/bug-set.sh qualify [--repo=<owner/name>] [--root=<repo>]
#        sh scripts/bug-set.sh build [--root=<repo>] [--set=<file>] [--ref=<branch>]
#        sh scripts/bug-set.sh mark [--root=<repo>] [--set=<file>] < verdicts
#        sh scripts/bug-set.sh score [--root=<repo>] [--fitness=<binary>] [--label=<version>]
#                                    [--out=<file>] [--test=<command>] [--timeout=<duration>]
#                                    [-- <fitness args>]
#        sh scripts/bug-set.sh rollup <score file>...

# `fitness docs bug-set` documents each subcommand and the files they read and write.

# It builds go/cmd/fitness-bugs from this checkout into go/bin and runs it in
# the folder it was started in, so it needs Go. Each run renames its own
# build into place, so no run starts a binary another is still writing.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
bin="$here/go/bin/fitness-bugs"
go -C "$here/go" build -o "$bin.$$" ./cmd/fitness-bugs
mv -f "$bin.$$" "$bin"
exec "$bin" "$@"
