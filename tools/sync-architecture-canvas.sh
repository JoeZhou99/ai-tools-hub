#!/usr/bin/env bash
#
# Copy the architecture Canvas into Cursor's workspace canvases directory so
# the IDE can compile and show it beside chat. Source of truth stays in-repo
# under docs/architecture/.
#
# Default destination: $HOME/.cursor/projects/<repo-path-with-slashes-replaced>/canvases/
#   e.g. /Users/you/proj/foo -> ~/.cursor/projects/Users-you-proj-foo/canvases/
#
# Override:
#   CURSOR_CANVAS_DIR  Target directory (file name is unchanged).

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/docs/architecture/mcp-skills-platform-architecture.canvas.tsx"
DEST_BASENAME="mcp-skills-platform-architecture.canvas.tsx"

usage() {
  cat <<'EOF'
Usage: sync-architecture-canvas.sh [--help]

Copies docs/architecture/mcp-skills-platform-architecture.canvas.tsx into
Cursor's canvases directory for live Canvas preview.

Environment:
  CURSOR_CANVAS_DIR  If set, copy into this directory (default: derived from
                     this repo's absolute path under ~/.cursor/projects/).
EOF
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

if [[ ! -f "$SRC" ]]; then
  echo "error: missing source: $SRC" >&2
  exit 1
fi

if [[ -n "${CURSOR_CANVAS_DIR:-}" ]]; then
  DEST_DIR="$CURSOR_CANVAS_DIR"
else
  rel="${ROOT:1}"
  project_id="${rel//\//-}"
  DEST_DIR="$HOME/.cursor/projects/$project_id/canvases"
fi

mkdir -p "$DEST_DIR"
cp "$SRC" "$DEST_DIR/$DEST_BASENAME"
printf 'Synced %s -> %s/%s\n' "$SRC" "$DEST_DIR" "$DEST_BASENAME"
