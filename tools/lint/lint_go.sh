#!/usr/bin/env bash
# Wrapper for golangci-lint invoked via `bazel run //tools/lint:go`.
#
# Env vars passed by Bazel via the sh_binary `env = {…}` attribute:
#   GOLANGCI_LINT    runfiles-relative path to the golangci-lint binary
#                    fetched per-platform by MODULE.bazel http_archive.
#   GOLANGCI_CONFIG  runfiles-relative path to the project .golangci.yml.
# Bazel-run-only:
#   BUILD_WORKSPACE_DIRECTORY  source root, set by `bazel run`.
#
# Args after `bazel run //tools/lint:go --` are forwarded; with no args we
# run the default target ("./..." relative to BUILD_WORKSPACE_DIRECTORY).
set -euo pipefail

: "${GOLANGCI_LINT:?GOLANGCI_LINT not set; invoke via bazel run}"
: "${GOLANGCI_CONFIG:?GOLANGCI_CONFIG not set; invoke via bazel run}"
: "${BUILD_WORKSPACE_DIRECTORY:?BUILD_WORKSPACE_DIRECTORY not set; invoke via bazel run}"

# Bazel sh_binary launches us with cwd == runfiles root and the env vars
# above set to runfiles-relative paths. Resolve to absolute BEFORE `cd`,
# since the relative paths only make sense from the runfiles root.
RUNFILES_ROOT="${RUNFILES_DIR:-$PWD}"
GOLANGCI_LINT_ABS="$RUNFILES_ROOT/$GOLANGCI_LINT"
GOLANGCI_CONFIG_ABS="$RUNFILES_ROOT/$GOLANGCI_CONFIG"

if [[ ! -x "$GOLANGCI_LINT_ABS" ]]; then
    echo "ERROR: golangci-lint not found at $GOLANGCI_LINT_ABS" >&2
    exit 1
fi
if [[ ! -f "$GOLANGCI_CONFIG_ABS" ]]; then
    echo "ERROR: .golangci.yml not found at $GOLANGCI_CONFIG_ABS" >&2
    exit 1
fi

cd "$BUILD_WORKSPACE_DIRECTORY"

# With explicit args, just forward (caller knows what they want).
if [[ $# -gt 0 ]]; then
    exec "$GOLANGCI_LINT_ABS" "$@"
fi

# Default mode: discover every Go module via go.work and lint each one
# in isolation. golangci-lint cannot natively span a workspace — it
# resolves "./..." against a single module's selected deps.
#
# `mapfile` is bash 4+; macOS ships bash 3.2 — use a portable IFS loop.
modules=()
while IFS= read -r m; do
    [[ -z "$m" ]] && continue
    modules+=("$m")
done < <(
    awk '
        /^use[[:space:]]*\(/ { in_block=1; next }
        in_block && /^\)/    { in_block=0; next }
        in_block             { gsub(/^[[:space:]]+|[[:space:]]+$/, ""); print }
        /^use[[:space:]]+\.\// {
            sub(/^use[[:space:]]+/, "")
            print
        }
    ' go.work
)

if [[ ${#modules[@]} -eq 0 ]]; then
    echo "ERROR: go.work has no 'use' entries — nothing to lint." >&2
    exit 2
fi

failed=0
for m in "${modules[@]}"; do
    echo "--- golangci-lint: $m ---"
    if ! ( cd "$m" && "$GOLANGCI_LINT_ABS" run --config "$GOLANGCI_CONFIG_ABS" ./... ); then
        failed=1
    fi
done
exit "$failed"
