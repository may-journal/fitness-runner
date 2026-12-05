#!/bin/sh
# Times the Claude Code edit hook on one new Markdown file in a temporary repo.

# Usage: sh scripts/edit-hook-time.sh <fitness binary> <checks folder> [runs]

# The checks folder is the one `sh tests/install-checks.sh` prints.

# Each run gets a new cache folder, as requirement 0005.7 gives it.
# KEEP_CACHE=1 shares one folder over the runs, as a working session does.

# It prints each run's milliseconds, then the best.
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
i=0
while [ "$i" -lt "$runs" ]; do
  i=$((i + 1))
  cache="$work/cache"
  if [ -z "${KEEP_CACHE:-}" ]; then cache="$work/cache-$i"; fi
  printf 'A short note.\n' >"$repo/note$i.md"
  event="{\"hook_event_name\":\"PostToolUse\",\"tool_name\":\"Write\",\"cwd\":\"$repo\",\"tool_input\":{\"file_path\":\"$repo/note$i.md\"}}"
  start="$(now)"
  printf '%s' "$event" | (cd "$repo" && FITNESS_CACHE_DIR="$cache" FITNESS_CHECKS_DIR="$checks" "$fitness" claude-hook)
  took=$(($(now) - start))
  echo "run $i: ${took} ms"
  if [ -z "$best" ] || [ "$took" -lt "$best" ]; then best="$took"; fi
done
echo "best: ${best} ms"
