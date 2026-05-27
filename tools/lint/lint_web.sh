#!/usr/bin/env bash
# Wrapper for biome invoked via `bazel run //tools/lint:web`.
#
# Today this is intentionally NOT hermetic — biome is installed under
# services/portal-web/node_modules by `npm install`. We invoke its binary
# directly with the project root (where biome.json lives) as cwd so the
# include / ignore globs in biome.json resolve correctly. Once M3 wires
# rules_js + a checked-in pnpm-lock.yaml, this script becomes a thin
# alias to a hermetic biome target.
#
# Args after `bazel run //tools/lint:web --` are forwarded; default is
# `biome ci .` (lint + format check, no auto-fix).
set -euo pipefail

: "${BUILD_WORKSPACE_DIRECTORY:?BUILD_WORKSPACE_DIRECTORY not set; invoke via bazel run}"

cd "$BUILD_WORKSPACE_DIRECTORY"

BIOME_BIN="services/portal-web/node_modules/.bin/biome"
if [[ ! -x "$BIOME_BIN" ]]; then
    cat >&2 <<EOF
ERROR: $BIOME_BIN not found.

Run once:
    cd services/portal-web && npm install

Then re-run: bazel run //tools/lint:web
EOF
    exit 2
fi

if [[ $# -eq 0 ]]; then
    # `biome ci` = lint + format-check + import-organize-check, no writes.
    # Target "." so biome walks the whole repo — its include / ignore
    # globs in //biome.json scope it to services/portal-web/**.
    set -- ci .
fi

exec "$BIOME_BIN" "$@"
