#!/usr/bin/env bash
# Mirror seed catalog rows into a fresh local stack so they're actually
# installable, before publish-pipeline is online.
#
# ⚠ NOT A PRODUCTION PATH. This script is a dev / bootstrap convenience:
#   * It bypasses signing, SBOM, vuln scanning, and approval — none of which
#     belong in a developer's local stack.
#   * It pulls upstream tarballs without provenance verification.
#   * It rewrites versions.artifact_sha by impersonating publish-pipeline's
#     output, so audit trails will show "no publish event for this hash".
#
# Use only:
#   * In docker compose for `dev`/local quickstart.
#   * In CI's e2e job, before publish-pipeline is wired up.
#
# Once publish-pipeline lands, delete this script (or gate it behind
# AI_TOOLS_HUB_DEV=1) — the production mirror flow is whatever
# publish-pipeline does, and having two paths that write artifact_sha
# competing is exactly the kind of thing supply-chain audits catch.
#
# What it does:
#   * For every seed MCP version (artifact_uri starts with npm:/pip:/oci:)
#       - export the manifest from Postgres
#       - kai canon-sha → real digest
#       - UPDATE versions.artifact_sha
#   * For every seed Skill version
#       - git clone (cached) anthropics/skills if needed
#       - tar+gzip the upstream skill directory
#       - upload to MinIO at the artifact_uri the seed declares
#       - sha256 the tarball
#       - UPDATE versions.artifact_sha
#   * Print a summary of which seeds are now installable end-to-end and
#     which (if any) couldn't be mirrored.
#
# Idempotent: re-running on already-mirrored seeds is a no-op (sha matches,
# tarball overwrite is fine).
#
# Pre-reqs: docker compose up, kai built (./bin/kai), git, shasum.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
COMPOSE="docker compose -f $ROOT/deploy/local/docker-compose.yml"
KAI="$ROOT/bin/kai"
UPSTREAM_REPO="https://github.com/anthropics/skills.git"
UPSTREAM_DIR="${SEED_MIRROR_CACHE:-/tmp/anthropics-skills}"
PLACEHOLDER='pending-publish-pipeline-mirror'

# Map seed-skill name → upstream repo subdir under skills/. Returns "" for
# skills not in the map; callers warn rather than guess. Uses a case statement
# instead of an associative array so the script works on macOS's stock bash 3.
upstream_dir_for() {
  case "$1" in
    pdf)            echo "skills/pdf" ;;
    docx)           echo "skills/docx" ;;
    xlsx)           echo "skills/xlsx" ;;
    pptx)           echo "skills/pptx" ;;
    skill-creator)  echo "skills/skill-creator" ;;
    *)              echo "" ;;
  esac
}

bold()  { printf '\033[1m%s\033[0m\n' "$*"; }
info()  { printf '  %s\n' "$*"; }
ok()    { printf '  \033[32m✓\033[0m %s\n' "$*"; }
warn()  { printf '  \033[33m!\033[0m %s\n' "$*"; }
fail()  { printf '  \033[31m✗\033[0m %s\n' "$*"; }

psql_query() {
  # Always pin stdin to /dev/null inside the loop body — `docker compose exec
  # -T` keeps the parent stdin open by default, which makes subsequent
  # `read -r` lose the rest of the rowset.
  $COMPOSE exec -T postgres psql -U postgres -d ai_tools_hub -tA -F$'\t' -v ON_ERROR_STOP=1 "$@" </dev/null
}

mc_in_minio() {
  $COMPOSE exec -T minio sh -c \
    "mc alias set local http://localhost:9000 minioadmin minioadmin >/dev/null && $1" </dev/null
}

# --- preflight -------------------------------------------------------------

[[ -x "$KAI" ]] || { fail "kai binary missing at $KAI — run: go build -o bin/kai ./cli/kai/cmd/kai"; exit 1; }
$COMPOSE ps postgres >/dev/null 2>&1 || { fail "docker compose stack is not up — run: $COMPOSE up -d"; exit 1; }

# Refuse to run against anything but the local docker compose stack. The
# script writes artifact_sha values that would normally come from
# publish-pipeline; if it ever points at staging/prod it would silently
# overwrite real provenance with mirror-time placeholders. Belt-and-braces
# check below: confirm the postgres container is owned by the local compose
# project (project name = repo dir), not just any container named "postgres".
project_name=$(basename "$ROOT" | tr '[:upper:]' '[:lower:]' | LC_ALL=C tr -dc 'a-z0-9_-')
if ! $COMPOSE ps postgres --format '{{.Project}}' 2>/dev/null | grep -Fxq "$project_name"; then
  fail "refusing to run: postgres container is not owned by the local compose project '$project_name'"
  fail "this script is a dev-only mirror; it must NOT touch staging/prod databases"
  exit 1
fi

bold "ai-tools-hub seed mirror"

# Track what worked and what didn't for the final report.
mirrored_mcp=()
mirrored_skill=()
skipped=()
already_real=()

# --- MCPs ------------------------------------------------------------------

bold ""
bold "== MCP versions =="

mcp_rows=$(mktemp)
psql_query -c "
  SELECT v.id, p.name, v.semver, v.artifact_sha
  FROM versions v JOIN packages p ON p.id = v.package_id
  WHERE p.id LIKE 'p_seed_%' AND p.kind = 'mcp'
  ORDER BY p.name;
" > "$mcp_rows"

while IFS=$'\t' read -r ver_id name semver sha_state; do
  [[ -z "$ver_id" ]] && continue
  if [[ "$sha_state" != "$PLACEHOLDER" ]]; then
    already_real+=("mcp/$name@$semver  (sha=${sha_state:0:12}…)")
    info "$name@$semver — already mirrored, skipping"
    continue
  fi
  info "$name@$semver — computing canonical sha"
  manifest=$(psql_query -c "SELECT manifest::text FROM versions WHERE id='$ver_id';")
  if [[ -z "$manifest" ]]; then
    fail "$name@$semver — manifest empty"
    skipped+=("mcp/$name@$semver  (manifest empty)")
    continue
  fi
  canon=$(printf '%s' "$manifest" | "$KAI" canon-sha)
  psql_query -c "UPDATE versions SET artifact_sha='$canon' WHERE id='$ver_id';" >/dev/null
  ok "$name@$semver  sha=${canon:0:16}…"
  mirrored_mcp+=("mcp/platform/$name@$semver")
done < "$mcp_rows"
rm -f "$mcp_rows"

# --- Skills ----------------------------------------------------------------

bold ""
bold "== Skill versions =="

# Lazy-clone upstream once.
if [[ -d "$UPSTREAM_DIR/.git" ]]; then
  info "upstream already cloned at $UPSTREAM_DIR (git pull --ff-only)"
  git -C "$UPSTREAM_DIR" pull --ff-only --quiet || warn "git pull failed; using existing checkout"
else
  info "cloning anthropics/skills → $UPSTREAM_DIR"
  git clone --depth 1 --quiet "$UPSTREAM_REPO" "$UPSTREAM_DIR"
fi

skill_rows=$(mktemp)
psql_query -c "
  SELECT v.id, p.name, v.semver, v.artifact_uri, v.artifact_sha
  FROM versions v JOIN packages p ON p.id = v.package_id
  WHERE p.id LIKE 'p_seed_%' AND p.kind = 'skill'
  ORDER BY p.name;
" > "$skill_rows"

while IFS=$'\t' read -r ver_id name semver artifact_uri sha_state; do
  [[ -z "$ver_id" ]] && continue
  if [[ "$sha_state" != "$PLACEHOLDER" ]]; then
    already_real+=("skill/$name@$semver  (sha=${sha_state:0:12}…)")
    info "$name@$semver — already mirrored, skipping"
    continue
  fi
  upstream_subdir="$(upstream_dir_for "$name")"
  if [[ -z "$upstream_subdir" ]]; then
    warn "$name@$semver — no upstream mapping; skipping (extend upstream_dir_for to add one)"
    skipped+=("skill/$name@$semver  (no upstream mapping)")
    continue
  fi
  src="$UPSTREAM_DIR/$upstream_subdir"
  if [[ ! -d "$src" ]]; then
    warn "$name@$semver — upstream dir $src not found; skipping"
    skipped+=("skill/$name@$semver  ($src missing)")
    continue
  fi
  # Pack into a deterministic temp file. tar without --sort isn't reproducible
  # across runs, but for sha verification it doesn't need to be — we hash and
  # store the same bytes we upload.
  tarball=$(mktemp -t "seed-mirror-$name-XXXXX.tar.gz")
  tar -czf "$tarball" -C "$src" .
  size=$(wc -c < "$tarball" | tr -d ' ')
  sha=$(shasum -a 256 "$tarball" | awk '{print $1}')

  # artifact_uri is "s3://<bucket>/<key>"; strip prefix to get bucket/key
  obj_path="${artifact_uri#s3://}"
  bucket="${obj_path%%/*}"
  key="${obj_path#*/}"

  $COMPOSE cp "$tarball" "minio:/tmp/seed-mirror-$name.tar.gz" </dev/null >/dev/null
  mc_in_minio "mc cp /tmp/seed-mirror-$name.tar.gz local/$bucket/$key" >/dev/null

  psql_query -c "UPDATE versions SET artifact_sha='$sha' WHERE id='$ver_id';" >/dev/null
  rm -f "$tarball"
  ok "$name@$semver  ${size}B  sha=${sha:0:16}…"
  mirrored_skill+=("skill/platform/$name@$semver")
done < "$skill_rows"
rm -f "$skill_rows"

# --- summary ---------------------------------------------------------------

bold ""
bold "== Summary =="
if [[ ${#mirrored_mcp[@]}   -gt 0 ]]; then bold "Now installable (MCPs): ${#mirrored_mcp[@]}"; for r in "${mirrored_mcp[@]}";   do ok   "$r"; done; fi
if [[ ${#mirrored_skill[@]} -gt 0 ]]; then bold "Now installable (Skills): ${#mirrored_skill[@]}"; for r in "${mirrored_skill[@]}"; do ok   "$r"; done; fi
if [[ ${#already_real[@]}   -gt 0 ]]; then bold "Already real (left alone):"; for r in "${already_real[@]}";   do info "$r"; done; fi
if [[ ${#skipped[@]}        -gt 0 ]]; then bold "Skipped:"; for r in "${skipped[@]}";        do warn "$r"; done; fi

bold ""
info "Try: kai install mcp/platform/filesystem --var WORKSPACE=\$(pwd) --ide claude"
info "     kai install skill/platform/pdf --ide claude"
