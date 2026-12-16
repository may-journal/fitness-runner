#!/bin/sh
# cspell:ignore endgroup
# Writes the seconds each requirement test took in CI to
# tests/requirement-times.tsv, which tests/requirements-shard.sh deals by.

# Usage: scripts/requirement-times.sh <log>..., each log one requirements
# job's output, such as <(gh run view RUN --log --job JOB).

# Pass every shard of a run, since a test takes the most seconds any log gives
# it. A test no log names keeps its row.
set -eu
if [ "$#" -eq 0 ]; then
  echo "usage: $0 <log>..." >&2
  exit 2
fi
times="$(dirname "$0")/../tests/requirement-times.tsv"
# Only rows in the group `bin/fitness-ci run-requirement-shard` prints count, and
# a CI log line opens with its job, step and timestamp before each.

# Each log's seconds over its wall time give how many seconds of cases CI runs
# at once, and the most wins.
new="$(awk -F'\t' '
  /(::|##\[)group(::|\])Requirement test times/ { group = 1; next }
  /(::|##\[)endgroup(::|\])/ { group = 0; next }
  !group { next }
  { sub(/^.*[[:space:]]requirement-/, "requirement-") }
  $1 == "requirement-time" && $2 ~ /^Test[A-Za-z0-9_]+$/ && NF == 4 {
    if ($3 > work[$2]) work[$2] = $3
    if ($4 > span[$2]) span[$2] = $4
    sum[FILENAME] += $3
  }
  $1 == "requirement-wall" && $2 > 0 { wall[FILENAME] = $2 }
  END {
    for (f in wall) if (sum[f] / wall[f] > parallel) parallel = sum[f] / wall[f]
    if (parallel) printf "parallel\t%.1f\n", parallel
    for (t in work) printf "%s\t%d\t%d\n", t, work[t] + 0.5, span[t] + 0.5
  }
' "$@")"
if [ -z "$new" ]; then
  echo "requirement-times.sh: the logs hold no requirement-time rows" >&2
  exit 1
fi
old="$(grep -v '^#' "$times" 2>/dev/null || true)"
{
  echo "# Each requirement test's seconds in CI and its longest case's; scripts/requirement-times.sh writes it."
  printf '%s\n%s\n' "$new" "$old" | awk -F'\t' 'NF >= 2 && !seen[$1]++' | LC_ALL=C sort
} >"$times.tmp"
mv "$times.tmp" "$times"
echo "requirement-times.sh: wrote $(grep -c '^Test' "$times") test times to $times"
