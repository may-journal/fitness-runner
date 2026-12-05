#!/bin/sh
# Times the Claude Code edit hook on one new Markdown file in a temporary repo.

# Usage: sh scripts/edit-hook-time.sh <fitness binary> <checks folder> [runs]

# The checks folder is the one `sh tests/install-checks.sh` prints.

# Each run gets a new cache folder, as requirement 0005.7 gives it.
# KEEP_CACHE=1 shares one folder over the runs, as a working session does.

# It prints each run's wall and processor milliseconds, then the best of
# each. Processor time counts the hook and every process it started, and
# moves less than wall time on a busy machine.
set -eu
fitness="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
checks="$2"
runs="${3:-7}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
repo="$work/repo"
mkdir -p "$repo"
git -C "$repo" init -q
printf '{}\n' >"$repo/.fitnessrc.json"
printf '# Example\n\nA short page.\n' >"$repo/README.md"
git -C "$repo" add .
git -C "$repo" -c user.name=t -c user.email=t@example.com commit -q -m "docs(readme): add the page"
repo="$(cd "$repo" && pwd -P)"
now() { perl -MTime::HiRes=time -e 'printf "%d\n", time * 1000'; }
best=""
least=""
i=0
while [ "$i" -lt "$runs" ]; do
  i=$((i + 1))
  cache="$work/cache"
  if [ -z "${KEEP_CACHE:-}" ]; then cache="$work/cache-$i"; fi
  printf 'A short note.\n' >"$repo/note$i.md"
  event="{\"hook_event_name\":\"PostToolUse\",\"tool_name\":\"Write\",\"cwd\":\"$repo\",\"tool_input\":{\"file_path\":\"$repo/note$i.md\"}}"
  start="$(now)"
  printf '%s' "$event" | (cd "$repo" && FITNESS_CACHE_DIR="$cache" FITNESS_CHECKS_DIR="$checks" \
    /usr/bin/time -p -o "$work/time" "$fitness" claude-hook)
  took=$(($(now) - start))
  cpu="$(awk '/^(user|sys) /{sum += $2} END {printf "%d", sum * 1000}' "$work/time")"
  echo "run $i: ${took} ms, cpu ${cpu} ms"
  if [ -z "$best" ] || [ "$took" -lt "$best" ]; then best="$took"; fi
  if [ -z "$least" ] || [ "$cpu" -lt "$least" ]; then least="$cpu"; fi
done
echo "best: ${best} ms, cpu ${least} ms"
