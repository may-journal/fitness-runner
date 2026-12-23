#!/bin/sh
# cspell:ignore endgroup SUBSEP
# Writes the seconds each requirement test took in CI to
# tests/requirement-times.tsv, which tests/requirements-shard.sh deals by.

# Usage: scripts/requirement-times.sh <log>..., each log one requirements
# job's output, such as <(gh run view RUN --log --job JOB).

# Pass every shard of runs, since a test takes the mean of the shares logs give
# it. A test no log names keeps its row.
set -eu
if [ "$#" -eq 0 ]; then
  echo "usage: $0 <log>..." >&2
  exit 2
fi
times="$(dirname "$0")/../tests/requirement-times.tsv"
# Only rows in the group `bin/fitness-ci run-requirement-shard` prints count, and
# a CI log line opens with its job, step and timestamp before each.

# A test weighs its share of its shard's wall time, as cases in a crowded shard
# each take longer. A shard's shares add up to its wall.
new="$(awk -F'\t' '
  /(::|##\[)group(::|\])Requirement test times/ { group = 1; next }
  /(::|##\[)endgroup(::|\])/ { group = 0; next }
  !group { next }
  { sub(/^.*[[:space:]]requirement-/, "requirement-") }
  $1 == "requirement-time" && $2 ~ /^Test[A-Za-z0-9_]+$/ && NF == 4 {
    seconds[FILENAME, $2] += $3
    if ($4 > span[$2]) span[$2] = $4
    sum[FILENAME] += $3
  }
  $1 == "requirement-wall" && $2 > 0 { wall[FILENAME] = $2 }
  END {
    # A log with no wall row gives no share, as its raw seconds would outweigh them.
    for (key in seconds) {
      split(key, part, SUBSEP)
      f = part[1]; t = part[2]
      if (!(f in wall) || sum[f] <= 0) continue
      total[t] += seconds[key] * wall[f] / sum[f]; logs[t]++
    }
    printf "parallel\t1.0\n"
    # Whole seconds dealt the shards most evenly in CI. A test under half a
    # second weighs 0, and the deal breaks those ties to the lighter shard.
    for (t in total) printf "%s\t%d\t%d\n", t, total[t] / logs[t] + 0.5, span[t] + 0.5
  }
' "$@")"
if [ -z "$new" ]; then
  echo "requirement-times.sh: the logs hold no requirement-time rows" >&2
  exit 1
fi
# Shares add up to wall time, so the parallel row is 1 and an older one goes.
old="$(grep '^Test' "$times" 2>/dev/null || true)"
{
  echo "# Each requirement test's seconds in CI and its longest case's; scripts/requirement-times.sh writes it."
  printf '%s\n%s\n' "$new" "$old" | awk -F'\t' 'NF >= 2 && !seen[$1]++' | LC_ALL=C sort
} >"$times.tmp"
mv "$times.tmp" "$times"
echo "requirement-times.sh: wrote $(grep -c '^Test' "$times") test times to $times"
