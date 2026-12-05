#!/bin/sh
# Shows that two fitness builds report the same on one tree, once times are
# masked.

# Usage: sh scripts/report-diff.sh <base fitness> <new fitness> <work tree>

# It runs `fitness --all` with the first build, then twice with the second.
# The last run reuses the passes the one before it saved.

# It prints each run's total line, wall time and peak memory, then `same` or
# the diff. Nothing is written to the tree.
set -eu
if [ "$#" -ne 3 ]; then
  echo "usage: $0 <base fitness> <new fitness> <git work tree>" >&2
  exit 2
fi
base="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
new="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
tree="$3"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# Times, the slowest line and the order of started checks differ run to run.
mask() {
  sed -E 's/[0-9]+(\.[0-9]+)?(ms|s)/TIME/g; s/ +/ /g' "$1" | grep -v -e '^Slowest:' -e '^ → ' >"$2"
}
run() {
  (cd "$tree" && NO_COLOR=1 /usr/bin/time -l -o "$work/$2.time" "$1" --all >"$work/$2.raw" 2>&1) || true
  mask "$work/$2.raw" "$work/$2.txt"
  total="$(grep -E '^(✓|✗)' "$work/$2.raw" | tail -1)"
  real="$(awk '/ real /{print $1}' "$work/$2.time")"
  peak="$(awk '/maximum resident set size/{print $1}' "$work/$2.time")"
  echo "$2: $total | real ${real}s | peak $((peak / 1048576)) MB"
}
run "$base" base
run "$new" new
run "$new" new-reused
if diff "$work/base.txt" "$work/new.txt" && diff "$work/base.txt" "$work/new-reused.txt"; then
  echo same
else
  exit 1
fi
