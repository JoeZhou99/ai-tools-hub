#!/usr/bin/env bash
# Verify the aggregator go.mod (tools/bazel-deps/go.mod) pins exactly the
# same versions for every direct dep that any per-service go.mod requires.
#
# Run locally:
#   bash tools/check-bazel-deps.sh
#
# CI runs this before `bazel build //...` to catch drift early.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
AGG="$ROOT/tools/bazel-deps/go.mod"

MODULES=(
  "cli/kai"
  "packages/go-common"
  "services/mcp-registry"
  "services/portal-api"
  "services/skills-registry"
)

# Print "pkg version" lines for every direct (non-indirect) dep in a go.mod.
extract_direct() {
  awk '
    /^require[[:space:]]*\(/      { in_block=1; next }
    in_block && /^\)/             { in_block=0; next }
    /\/\/[[:space:]]*indirect/    { next }
    in_block && /^[[:space:]]*[a-z]/ {
      gsub(/^[[:space:]]+/, "")
      gsub(/[[:space:]]*$/, "")
      print
    }
  ' "$1"
}

# Look up a package in the aggregator. Echoes its pinned version, or empty.
agg_version_of() {
  awk -v want="$1" '
    /^require[[:space:]]*\(/ { in_block=1; next }
    in_block && /^\)/        { in_block=0; next }
    in_block && $1 == want   { print $2; exit }
  ' "$AGG"
}

fail=0
while IFS= read -r m; do
  while IFS= read -r line; do
    [[ -z "$line" ]] && continue
    pkg="${line%% *}"
    ver="${line##* }"
    # The local replace target is never published, ignore it.
    [[ "$pkg" == "github.com/org/ai-tools-hub/packages/go-common" ]] && continue
    agg_ver="$(agg_version_of "$pkg")"
    if [[ -z "$agg_ver" ]]; then
      echo "MISSING in tools/bazel-deps/go.mod: $pkg (required by $m at $ver)"
      fail=1
    elif [[ "$agg_ver" != "$ver" ]]; then
      echo "VERSION DRIFT: $pkg — $m pins $ver, tools/bazel-deps pins $agg_ver"
      fail=1
    fi
  done < <(extract_direct "$ROOT/$m/go.mod")
done < <(printf '%s\n' "${MODULES[@]}")

if [[ $fail -ne 0 ]]; then
  echo
  echo "Fix: edit tools/bazel-deps/go.mod to match, then:"
  echo "  cd tools/bazel-deps && GOWORK=off go mod tidy"
  echo "  cd .. && bazel mod tidy && bazel run //:gazelle"
  exit 1
fi

echo "OK: every direct dep in $AGG matches per-service go.mod versions."
