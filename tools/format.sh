#!/usr/bin/env bash
# tools/format.sh — auto-format every language in the repo.
#
# Usage:
#   tools/format.sh           # format everything in-place
#   tools/format.sh --check   # exit non-zero if anything is unformatted
#
# Languages covered:
#   - Bazel BUILD / .bzl / MODULE.bazel   (buildifier)
#   - Go                                   (golangci-lint run --fix via gofmt/goimports)
#   - TypeScript / JSON                    (biome)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

CHECK=0
for arg in "$@"; do
    case "$arg" in
        --check) CHECK=1 ;;
        *) echo "Unknown argument: $arg" >&2; exit 2 ;;
    esac
done

failed=()

run_step() {
    local name="$1"
    shift
    echo
    echo "=== format: $name ==="
    if "$@"; then
        echo "--- $name OK ---"
    else
        echo "--- $name FAILED ---" >&2
        failed+=("$name")
    fi
}

# --- Buildifier -----------------------------------------------------------
if [[ $CHECK -eq 1 ]]; then
    run_step "buildifier" bazel run --ui_event_filters=-info,-stdout,-stderr //:buildifier_check
else
    run_step "buildifier" bazel run --ui_event_filters=-info,-stdout,-stderr //:buildifier
fi

# --- Go (golangci-lint --fix runs gofmt + goimports) ----------------------
if [[ $CHECK -eq 1 ]]; then
    run_step "go" bazel run --ui_event_filters=-info,-stdout,-stderr //tools/lint:go
else
    run_step "go" bazel run --ui_event_filters=-info,-stdout,-stderr //tools/lint:go -- run --fix ./...
fi

# --- TypeScript / JSON (biome) -------------------------------------------
BIOME_BIN="services/portal-web/node_modules/.bin/biome"
if [[ ! -x "$BIOME_BIN" ]]; then
    echo "WARN: biome not found; skipping web format. Run: cd services/portal-web && npm install" >&2
else
    if [[ $CHECK -eq 1 ]]; then
        run_step "web (biome)" "$BIOME_BIN" ci .
    else
        run_step "web (biome)" "$BIOME_BIN" check --write .
    fi
fi

if [[ ${#failed[@]} -ne 0 ]]; then
    echo
    echo "FAILED: ${failed[*]}" >&2
    exit 1
fi

echo
echo "All formatters passed."
