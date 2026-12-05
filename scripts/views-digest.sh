#!/bin/sh
# Prints the SHA-256 of the views pack and index a fitness binary shares in
# one tree. Two builds that print the same hashes share the same bytes.

# Usage: scripts/views-digest.sh <fitness binary> <git work tree>

# A run of two stand-in file checks builds the views, and the first hashes
# them. Nothing is written to the tree.
set -eu
if [ "$#" -ne 2 ]; then
  echo "usage: $0 <fitness binary> <git work tree>" >&2
  exit 2
fi
fitness="$(command -v "$1")"
fitness="$(cd "$(dirname "$fitness")" && pwd)/$(basename "$fitness")"
tree="$2"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
for name in views-digest views-digest-twin; do
  cat >"$work/fitness-check-$name" <<CHECK
#!/bin/sh
if [ "\${1:-}" = "--describe" ]; then
  echo '{"name":"$name","scope":"files","protocol":1}'
  exit 0
fi
if [ "$name" = views-digest ]; then
  (cd "\$FITNESS_VIEWS_DIR" && shasum -a 256 views index.json) >"$work/digest"
fi
echo '{"ok":true,"errors":[],"filesChecked":0}'
CHECK
  chmod +x "$work/fitness-check-$name"
done
(cd "$tree" && FITNESS_CHECKS_DIR="$work" "$fitness" --no-builtins --all \
  --policy=external --checks=views-digest,views-digest-twin >"$work/run.log" 2>&1) || {
  cat "$work/run.log" >&2
  exit 1
}
cat "$work/digest"
