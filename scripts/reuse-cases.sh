#!/bin/sh
# Times `fitness --all` in the four cases a reused pass meets.

# Two are a cold run and a warm run with no change. The other two are warm
# runs, one after a Markdown edit and one after a code edit.

# Usage: sh scripts/reuse-cases.sh <fitness binary> <checks folder> <git work tree> [out folder] [rounds]

# The checks folder is the one `sh tests/install-checks.sh` prints.

# It clones the work tree and edits only the clone, so nothing is written to
# the tree.

# One edit appends a line to the clone's README.md, or else to its first
# tracked Markdown file. The other appends a comment to its first tracked Go
# or Swift file.

# One run that reuses nothing comes first, to warm the tools the checks
# start. Each round then takes a new cache folder and runs the four cases.

# It prints each case's started checks, total line and peak memory, with
# the best total, wall time and processor time of its rounds.

# With an out folder it also saves each case's report there, times masked,
# so `diff -r` compares the folders of two builds.
set -eu
if [ "$#" -lt 3 ]; then
  echo "usage: $0 <fitness binary> <checks folder> <git work tree> [out folder] [rounds]" >&2
  exit 2
fi
fitness="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
checks="$(cd "$2" && pwd)"
tree="$3"
out="${4:-}"
rounds="${5:-3}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
git clone -q "$tree" "$work/repo"
repo="$(cd "$work/repo" && pwd -P)"
markdown="$(git -C "$repo" ls-files README.md)"
if [ -z "$markdown" ]; then markdown="$(git -C "$repo" ls-files '*.md' | head -1)"; fi
code="$(git -C "$repo" ls-files '*.go' '*.swift' | head -1)"
# Times, the slowest line and the order of started checks and of the
# repo's own check builds differ run to run.
mask() {
  sed -E 's/[0-9]+(\.[0-9]+)?(ms|s)/TIME/g; s/ +/ /g' "$1" |
    grep -v -e '^Slowest:' -e '^ → ' -e '^fitness: building ' >"$2"
}
# run <case> <round> <cache folder> runs the suite once and records it.
run() {
  (cd "$repo" && NO_COLOR=1 FITNESS_CHECKS_DIR="$checks" FITNESS_CACHE_DIR="$3" \
    /usr/bin/time -l -o "$work/$1.time" "$fitness" --all --json="$work/$1.json" >"$work/$1.raw" 2>&1) || true
  mask "$work/$1.raw" "$work/$1.txt"
  if [ -n "$out" ] && [ "$2" = 1 ]; then
    mkdir -p "$out"
    cp "$work/$1.txt" "$out/$1.txt"
  fi
  awk '/ real /{print $1 * 1000}' "$work/$1.time" >>"$work/$1.real"
  awk '/ real /{print ($3 + $5) * 1000}' "$work/$1.time" >>"$work/$1.cpu"
  grep -E '^(✓|✗)' "$work/$1.raw" | tail -1 | sed -E 's/.* · ([0-9]+)ms$/\1/' >>"$work/$1.total"
}
# report <case> prints what the case's last run started, its total line, and
# the best total, wall and processor time of its rounds.
report() {
  ran="$(grep -c '"name"' "$work/$1.json")"
  reused="$(grep -c '"reused": true' "$work/$1.json" || true)"
  total="$(grep -E '^(✓|✗)' "$work/$1.raw" | tail -1 | sed -E 's/ · [0-9]+ms$//')"
  peak="$(awk '/maximum resident set size/{print $1}' "$work/$1.time")"
  echo "$1: started $((ran - reused)) of $ran | $total | best total $(best "$1.total") ms," \
    "real $(best "$1.real") ms, cpu $(best "$1.cpu") ms | peak $((peak / 1048576)) MB"
}
# best <file> prints the smallest number among the file's lines.
best() {
  sort -n "$work/$1" | head -1
}
(cd "$repo" && FITNESS_NO_CACHE=1 FITNESS_CHECKS_DIR="$checks" FITNESS_CACHE_DIR="$work/warm-up" "$fitness" --all >/dev/null 2>&1) || true
round=0
while [ "$round" -lt "$rounds" ]; do
  round=$((round + 1))
  cache="$work/cache-$round"
  run cold "$round" "$cache"
  run warm "$round" "$cache"
  printf '\nA short note for round %s.\n' "$round" >>"$repo/$markdown"
  run markdown-edit "$round" "$cache"
  printf '\n// A short note for round %s.\n' "$round" >>"$repo/$code"
  run code-edit "$round" "$cache"
done
echo "edited $markdown and $code"
for name in cold warm markdown-edit code-edit; do
  report "$name"
done
