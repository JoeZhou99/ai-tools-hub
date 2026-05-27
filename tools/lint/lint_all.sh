#!/usr/bin/env bash
# Top-level lint aggregator invoked via `bazel run //:lint`.
#
# Runs every language-specific lint target in series. We re-invoke
# `bazel run //...` rather than calling the binaries directly so that
# each target gets its data deps materialised correctly via runfiles.
#
# Exit code is non-zero if ANY linter fails; we keep going past the
# first failure so contributors see all issues at once. CI passes
# `--fail-fast` to flip that behaviour.
set -uo pipefail

: "${BUILD_WORKSPACE_DIRECTORY:?BUILD_WORKSPACE_DIRECTORY not set; invoke via bazel run}"

cd "$BUILD_WORKSPACE_DIRECTORY" || exit

FAIL_FAST=0
for arg in "$@"; do
    case "$arg" in
        --fail-fast) FAIL_FAST=1 ;;
        *) echo "Unknown argument: $arg" >&2; exit 2 ;;
    esac
done
# Clear positional params so they are not forwarded to sub-targets.
set --

failed=()

run_step() {
    local name="$1"
    shift
    echo
    echo "=== lint: $name ==="
    if "$@"; then
        echo "--- $name OK ---"
    else
        echo "--- $name FAILED ---" >&2
        failed+=("$name")
        if [[ $FAIL_FAST -eq 1 ]]; then
            return 1
        fi
    fi
}

# Order: cheapest -> most expensive. Buildifier is fastest; Go vet is
# implicit during `bazel build` (via nogo), so we don't repeat it here.
run_step "buildifier"  bazel run --ui_event_filters=-info,-stdout,-stderr //:buildifier_check
run_step "shellcheck"  bazel run --ui_event_filters=-info,-stdout,-stderr //tools/lint:sh -- "$@"
run_step "go (golangci-lint)" bazel run --ui_event_filters=-info,-stdout,-stderr //tools/lint:go
run_step "web (biome)" bazel run --ui_event_filters=-info,-stdout,-stderr //tools/lint:web

if [[ ${#failed[@]} -ne 0 ]]; then
    echo
    echo "FAILED: ${failed[*]}" >&2
    exit 1
fi

echo
echo "All linters passed."
