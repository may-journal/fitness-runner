#!/bin/sh
# Compares two fitness builds on one repo with hyperfine, case by case.

# Usage: sh scripts/bench-runs.sh <base fitness> <new fitness> <checks folder> <git work tree> [runs] [cases]

# The checks folder is the one `sh tests/install-checks.sh` prints.

# Each run drops the variables hyperfine sets per run. A user's terminal
# lacks them.

# BASE_CHECKS and NEW_CHECKS, when set, replace it for each build, to time
# two builds of the checks under one fitness.

# Each build runs each case 10 times unless runs says otherwise.

# Cases is a list from cold, warm, nocache, markdown, code, hook and branch;
# all but branch by default.

# It clones the work tree and edits only the clone.

# Each build keeps its own cache folder, so neither reuses what the other saved.

# cold: the build's cache folder is removed before each run.

# warm: nothing changed since the build's last run.

# nocache: warm, with FITNESS_NO_CACHE=1 set for both builds, which a build
# that reuses no result ignores.

# markdown: README.md, or the first tracked Markdown file, gains a new line for one run.

# code: the first tracked Go or Swift file gains a new comment for one run.

# hook: `fitness claude-hook` judges one new Markdown file in a small repo, with a new cache folder.

# branch: `fitness branch-check` judges the work tree's own branch and its open PR, in place.

# Only branch reads the work tree itself, and it changes nothing there. It is
# not among the defaults, since it reads GitHub.

# The builds take turns and swap who goes first, so a change in load hits both alike.

# Each case first runs each build once and keeps no time from it.

# Every appended line is new, so an edit run never meets a saved pass for it.

# It prints each build's median wall time, median processor time, runs and load average.

# Processor time sums user and system time over the build and each process it waited on.

# It moves far less than wall time on a busy machine.
set -eu
if [ "$#" -lt 4 ]; then
  echo "usage: $0 <base fitness> <new fitness> <checks folder> <git work tree> [runs] [cases]" >&2
  exit 2
fi
command -v hyperfine >/dev/null || { echo "$0: needs hyperfine (brew install hyperfine)" >&2; exit 2; }
abs() { echo "$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"; }
base="$(abs "$1")"
new="$(abs "$2")"
checks="$(cd "$3" && pwd)"
tree="$(cd "$4" && pwd -P)"
runs="${5:-10}"
cases="${6:-cold warm nocache markdown code hook}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
git clone -q "$tree" "$work/repo"
repo="$(cd "$work/repo" && pwd -P)"
markdown="$(git -C "$repo" ls-files README.md)"
if [ -z "$markdown" ]; then markdown="$(git -C "$repo" ls-files '*.md' | head -1)"; fi
code="$(git -C "$repo" ls-files '*.go' '*.swift' | head -1)"
hook_tree="$work/hook"
mkdir -p "$hook_tree"
git -C "$hook_tree" init -q
printf '{}\n' >"$hook_tree/.fitnessrc.json"
printf '# Example\n\nA short page.\n' >"$hook_tree/README.md"
git -C "$hook_tree" add .
git -C "$hook_tree" -c user.name=t -c user.email=t@example.com commit -q -m "docs(readme): add the page"
hook_tree="$(cd "$hook_tree" && pwd -P)"
echo 0 >"$work/count"
# The hook skips an event it met before, so each run's event has its own id.
event="{\"hook_event_name\":\"PostToolUse\",\"tool_name\":\"Write\",\"tool_use_id\":\"bench-%s\",\"cwd\":\"$hook_tree\",\"tool_input\":{\"file_path\":\"$hook_tree/note.md\"}}"
# next prints a number no earlier call printed.
next="n=\$((\$(cat '$work/count') + 1)); echo \$n >'$work/count'"
cmd() { # cmd <build> <case> prints the timed command.
  dir="$(eval echo "\${$(echo "$1" | tr a-z A-Z)_CHECKS:-}")"
  dir="$(cd "${dir:-$checks}" && pwd)"
  drop="env -u HYPERFINE_ITERATION -u HYPERFINE_RANDOMIZED_ENVIRONMENT_OFFSET"
  if [ "$2" = hook ]; then
    echo "cd '$hook_tree' && $drop FITNESS_CACHE_DIR='$work/hook-$1' FITNESS_CHECKS_DIR='$dir' '$(eval echo "\$$1")' claude-hook <'$work/event'"
  elif [ "$2" = branch ]; then
    echo "cd '$tree' && $drop NO_COLOR=1 FITNESS_CACHE_DIR='$work/cache-$1' FITNESS_CHECKS_DIR='$dir' '$(eval echo "\$$1")' branch-check"
  else
    nocache=""
    if [ "$2" = nocache ]; then nocache="FITNESS_NO_CACHE=1 "; fi
    echo "cd '$repo' && $drop NO_COLOR=1 ${nocache}FITNESS_CACHE_DIR='$work/cache-$1' FITNESS_CHECKS_DIR='$dir' '$(eval echo "\$$1")' --all"
  fi
}
prep() { # prep <build> <case> prints what runs before each timed run.
  case "$2" in
  cold) echo "rm -rf '$work/cache-$1'" ;;
  warm | nocache | branch) echo "true" ;;
  markdown) echo "$next; printf '\nA short note %s.\n' \$n >>'$repo/$markdown'" ;;
  code) echo "$next; printf '\n// A short note %s.\n' \$n >>'$repo/$code'" ;;
  hook) echo "rm -rf '$work/hook-$1'; $next; printf 'A short note %s.\n' \$n >'$hook_tree/note.md'; printf '$event' \$n >'$work/event'" ;;
  esac
}
undo() { # undo <case> prints what runs after each timed run.
  case "$1" in
  markdown) echo "git -C '$repo' checkout -q -- '$markdown'" ;;
  code) echo "git -C '$repo' checkout -q -- '$code'" ;;
  *) echo "true" ;;
  esac
}
# round <case> <first> <second> <runs> <json> runs both builds, one after the other.
round() {
  hyperfine -S -i --style none --runs "$4" --export-json "$5" \
    --prepare "$(prep "$2" "$1")" --conclude "$(undo "$1")" -n "$2" "$(cmd "$2" "$1")" \
    --prepare "$(prep "$3" "$1")" --conclude "$(undo "$1")" -n "$3" "$(cmd "$3" "$1")" >/dev/null 2>"$work/hyperfine.log" ||
    { cat "$work/hyperfine.log" >&2; exit 1; }
}
load() { sysctl -n vm.loadavg | awk '{print $2}'; }
echo "repo $tree, edited $markdown and $code, $runs runs per build and case"
printf '%-9s %-6s %10s %10s %5s %s\n' case build wall-ms cpu-ms runs load
for c in $cases; do
  before="$(load)"
  round "$c" base new 1 "$work/first.json"
  i=0
  while [ "$i" -lt "$runs" ]; do
    i=$((i + 1))
    if [ $((i % 2)) = 1 ]; then round "$c" base new 1 "$work/$c-$i.json"; else round "$c" new base 1 "$work/$c-$i.json"; fi
  done
  after="$(load)"
  for b in base new; do
    jq -s --arg b "$b" '[.[].results[] | select(.name == $b) | .measurements[]]
      | def median: sort | (.[(length - 1) / 2 | floor] + .[length / 2 | floor]) / 2 * 1000 | round;
      "\([.[].time_wall_clock.value] | median) \([.[].time_cpu.value] | median) \(length)"' -r \
      "$work/$c"-*.json | {
      read -r wall cpu n
      printf '%-9s %-6s %10s %10s %5s %s\n' "$c" "$b" "$wall" "$cpu" "$n" "$before to $after"
    }
  done
done
