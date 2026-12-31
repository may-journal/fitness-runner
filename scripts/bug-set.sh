#!/bin/sh
# Scores a fitness build on a repo's past bugs, as `go -C go doc ./cmd/fitness-bugs` explains flag by flag.
# Usage: sh scripts/bug-set.sh qualify [--repo=<owner/name>], sh scripts/bug-set.sh build --set=<file>, sh scripts/bug-set.sh mark --set=<file> < verdicts
#        sh scripts/bug-set.sh score --set=<file> --out=<file> [--label=<version>] [--test=<command>] [--timeout=<duration>]
#        sh scripts/bug-set.sh rollup <score file>..., sh scripts/bug-set.sh publish --pr=<link> --commit=<full ID> <score file>...
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
bin="$here/go/bin/fitness-bugs"
go -C "$here/go" build -o "$bin.$$" ./cmd/fitness-bugs
mv -f "$bin.$$" "$bin" # a rename, so no run starts a binary another is still writing
exec "$bin" "$@"
