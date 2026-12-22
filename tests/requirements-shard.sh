#!/bin/sh
# Runs shard SHARD of COUNT of the requirement tests, the root's and each language package's, so CI splits them across jobs.

# Usage: sh tests/requirements-shard.sh SHARD COUNT [go test flags...], which
# exits 2 when SHARD is out of range or holds no tests.

# Or: sh tests/requirements-shard.sh deal COUNT prints the shard, seconds,
# longest case and name of each test named on stdin.
set -eu
cd "$(dirname "$0")/.."

# deal prints each test named on stdin with its shard of COUNT, its seconds and
# its longest case. Both come from tests/requirement-times.tsv, or the rows' mean.

# A shard takes its seconds over the parallel row, or its longest case when that
# is longer. The slowest test goes first, where its shard ends soonest, on a tie the lighter.
deal() {
  times=tests/requirement-times.tsv
  [ -f "$times" ] || { echo "requirements-shard: $times is missing" >&2; exit 1; }
  awk -F'\t' '
    FNR == NR {
      if ($1 == "parallel") parallel = $2
      else if ($0 !~ /^#/ && NF == 3) { work[$1] = $2; span[$1] = $3; works += $2; spans += $3; rows++ }
      next
    }
    NF {
      w = ($1 in work) ? work[$1] : (rows ? works / rows : 1)
      s = ($1 in span) ? span[$1] : (rows ? spans / rows : 1)
      printf "%012.3f\t%s\t%s\t%s\n", w, s, $1, (parallel ? parallel : 1)
    }
  ' "$times" - | LC_ALL=C sort -t"$(printf '\t')" -k1,1r -k3,3 | awk -v count="$1" -F'\t' '
    {
      soonest = 0
      for (s = 1; s <= count; s++) {
        end = (load[s] + $1) / $4
        if (longest[s] > end) end = longest[s]
        if ($2 > end) end = $2
        if (!soonest || end < soonest_end || (end == soonest_end && load[s] < load[soonest])) { soonest = s; soonest_end = end }
      }
      load[soonest] += $1
      if ($2 > longest[soonest]) longest[soonest] = $2
      printf "%d\t%s\t%s\t%s\n", soonest, $1 + 0, $2, $3
    }'
}

if [ "${1:-}" = deal ]; then
  case "${2:-}" in "" | *[!0-9]* | 0)
    echo "requirements-shard: deal needs a COUNT of 1 or more, got '${2:-}'" >&2
    exit 2
    ;;
  esac
  deal "$2"
  exit 0
fi
shard="$1"
count="$2"
shift 2
case "$shard$count" in *[!0-9]*) shard=0 ;; esac
if [ "$shard" -lt 1 ] || [ "$shard" -gt "$count" ]; then
  echo "requirements-shard: SHARD must be from 1 to COUNT, got $shard of $count" >&2
  exit 2
fi
# deal runs inside a pipeline, where its exit would end only a subshell.
[ -f tests/requirement-times.tsv ] || { echo "requirements-shard: tests/requirement-times.tsv is missing" >&2; exit 1; }
FITNESS_CHECKS_DIR="$(sh tests/install-checks.sh)"
export FITNESS_CHECKS_DIR
names="$(go -C go test ./requirements ./pkg/lang/.../requirements -list '^Test' |
  grep '^Test' | sort -u | deal "$count" |
  awk -v shard="$shard" -F'\t' '$1 == shard { print $4 }' |
  paste -sd '|' -)"
if [ -z "$names" ]; then
  echo "requirements-shard: shard $shard of $count holds no tests" >&2
  exit 2
fi
exec go -C go test ./requirements ./pkg/lang/.../requirements -count=1 -parallel 32 -run "^($names)\$" "$@"
