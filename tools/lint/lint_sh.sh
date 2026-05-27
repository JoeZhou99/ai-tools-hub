#!/usr/bin/env bash
# Wrapper for shellcheck invoked via `bazel run //tools/lint:sh`.
#
# Bazel passes us SHELLCHECK_BIN pointing at the per-platform binary
# downloaded by MODULE.bazel's http_archive() rules. Hermetic — same
# v0.10.0 binary runs locally and in CI.
#
# By default we lint every checked-in shell script under tools/, deploy/
# scripts, and CLI helpers. Pass explicit paths after `--` to override.
set -euo pipefail

: "${SHELLCHECK_BIN:?SHELLCHECK_BIN not set; invoke via bazel run}"
: "${BUILD_WORKSPACE_DIRECTORY:?BUILD_WORKSPACE_DIRECTORY not set; invoke via bazel run}"

# Resolve runfiles path BEFORE `cd` to BUILD_WORKSPACE_DIRECTORY.
RUNFILES_ROOT="${RUNFILES_DIR:-$PWD}"
SHELLCHECK_ABS="$RUNFILES_ROOT/$SHELLCHECK_BIN"

if [[ ! -x "$SHELLCHECK_ABS" ]]; then
    echo "ERROR: shellcheck not found at $SHELLCHECK_ABS" >&2
    exit 1
fi

cd "$BUILD_WORKSPACE_DIRECTORY"

if [[ $# -eq 0 ]]; then
    # Find every checked-in *.sh; exclude vendored / generated trees.
    # `mapfile` is bash 4+; macOS ships bash 3.2 — use a portable IFS loop.
    targets=()
    while IFS= read -r f; do
        [[ -z "$f" ]] && continue
        targets+=("$f")
    done < <(
        find . \
            -path './node_modules' -prune -o \
            -path './bazel-*' -prune -o \
            -path '*/node_modules' -prune -o \
            -path './.git' -prune -o \
            -type f -name '*.sh' -print | sort
    )
    if [[ ${#targets[@]} -eq 0 ]]; then
        echo "No shell scripts found." >&2
        exit 0
    fi
    set -- "${targets[@]}"
fi

# .shellcheckrc at the repo root is auto-discovered by shellcheck.
# Explicitly pass --severity for environments where rcfile parsing is unreliable
# (e.g. Bazel sandboxed execution).
exec "$SHELLCHECK_ABS" --severity=warning "$@"
