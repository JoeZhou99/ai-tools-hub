#!/usr/bin/env bash
#
# Full end-to-end smoke test for M1.
#
# Pre-conditions:
#   * docker compose stack from deploy/local/docker-compose.yml is up
#   * kai built into ./bin/kai
#
# What it proves:
#   1. publisher (Alice) logs in
#   2. Alice publishes mcp/team-pay/echo@${SEMVER}
#   3. consumer (Bob) logs in (separate config dir, same as another developer)
#   4. Bob searches the registry and finds it
#   5. Bob creates an install token (proves authz flow works)
#   6. Bob installs into Cursor + Codex (writes to throwaway HOME so we don't
#      touch the developer's real ~/.cursor/mcp.json)
#   7. We verify the resulting mcp.json / config.toml round-trip
#   8. We launch the echo MCP exactly the way Cursor would and verify it
#      responds to a JSON-RPC echo call.
#
# Each step prints "OK" or fails the script with `set -e`.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CLI="$ROOT/bin/kai"
PORTAL_URL="http://localhost:8080"
MCP_REGISTRY_URL="http://localhost:8081"
SKILLS_REGISTRY_URL="http://localhost:8082"

# Two throwaway "home" directories so we can simulate two developers without
# touching the real ~/.config and ~/.cursor.
ALICE_HOME="$(mktemp -d -t kai-alice-XXXXXX)"
BOB_HOME="$(mktemp -d -t kai-bob-XXXXXX)"
trap 'rm -rf "$ALICE_HOME" "$BOB_HOME"' EXIT

# Fixed version per run; the script wipes any previous echo / hello-world
# rows below before publishing, so re-runs are deterministic. The patch
# component matches examples/mcp-echo/mcp.json so a developer who reads
# that manifest sees the same version this script publishes.
SEMVER="1.0.1"

run_cli() {
  local user_home="$1"; shift
  HOME="$user_home" XDG_CONFIG_HOME="$user_home/.config" \
    KAI_REGISTRY="$PORTAL_URL" \
    "$CLI" "$@"
}

step() { printf "\n\033[1;36m%s\033[0m\n" "▶ $*"; }
ok()   { printf "  \033[1;32m✓\033[0m %s\n" "$*"; }

# --- 0. Build the echo MCP image -------------------------------------------
# The published manifest references ai-tools-hub/mcp-echo:1.0.1, so the image
# must exist on the host docker daemon before any IDE (or this script) tries
# to launch it via `docker run`.
step "0. docker build ai-tools-hub/mcp-echo:1.0.1"
docker build -q -t ai-tools-hub/mcp-echo:1.0.1 "$ROOT/examples/mcp-echo" >/dev/null
ok "echo MCP image built"

# --- 0a. Reset prior test artifacts so SEMVER stays fixed ------------------
# This script publishes mcp/team-pay/echo and skill/team-fe/hello-world at a
# pinned SEMVER. Re-runs would collide on (package_id, semver) UNIQUE if we
# didn't drop earlier rows. The earlier "1.0.<unix-ts>" workaround papered
# over this but leaked unreal versions into the catalog UI.
#
# FK chain for versions: install_tokens → versions, approvals → versions.
# Drop them first, then versions, then packages (cascades subscriptions).
step "0a. Reset prior e2e versions for echo + hello-world"
COMPOSE="docker compose -f $ROOT/deploy/local/docker-compose.yml"
$COMPOSE exec -T postgres psql -U postgres -d ai_tools_hub -v ON_ERROR_STOP=1 -q <<'SQL' >/dev/null
WITH stale AS (
  SELECT v.id AS version_id, v.package_id
  FROM versions v JOIN packages p ON p.id = v.package_id
  WHERE (p.kind = 'mcp'   AND p.namespace = 'team-pay' AND p.name = 'echo')
     OR (p.kind = 'skill' AND p.namespace = 'team-fe'  AND p.name = 'hello-world')
)
DELETE FROM install_tokens WHERE version_id IN (SELECT version_id FROM stale);

DELETE FROM approvals WHERE version_id IN (
  SELECT v.id FROM versions v JOIN packages p ON p.id = v.package_id
  WHERE (p.kind = 'mcp'   AND p.namespace = 'team-pay' AND p.name = 'echo')
     OR (p.kind = 'skill' AND p.namespace = 'team-fe'  AND p.name = 'hello-world')
);

DELETE FROM versions WHERE package_id IN (
  SELECT id FROM packages
  WHERE (kind = 'mcp'   AND namespace = 'team-pay' AND name = 'echo')
     OR (kind = 'skill' AND namespace = 'team-fe'  AND name = 'hello-world')
);

DELETE FROM packages
WHERE (kind = 'mcp'   AND namespace = 'team-pay' AND name = 'echo')
   OR (kind = 'skill' AND namespace = 'team-fe'  AND name = 'hello-world');
SQL
ok "stale e2e rows cleared"

# --- 1. Alice logs in -------------------------------------------------------
step "1. Alice (publisher) logs in"
run_cli "$ALICE_HOME" login --dev-email alice@example.com --dev-name "Alice (Payments)" >/dev/null
run_cli "$ALICE_HOME" whoami | grep -q alice@example.com
ok "alice authenticated"

# --- 2. Alice publishes -----------------------------------------------------
step "2. Alice publishes mcp/team-pay/echo@${SEMVER}"
run_cli "$ALICE_HOME" publish mcp/team-pay/echo@${SEMVER} \
  --manifest "$ROOT/examples/mcp-echo/mcp.json" \
  --visibility internal --team t_payments | tee /tmp/m1-publish.log
grep -q "Published mcp/team-pay/echo@${SEMVER}" /tmp/m1-publish.log
ok "publish acknowledged"

# --- 3. Bob logs in (different identity, fresh config) ----------------------
step "3. Bob (consumer) logs in from a clean home dir"
run_cli "$BOB_HOME" login --dev-email bob@example.com --dev-name "Bob (Frontend)" >/dev/null
run_cli "$BOB_HOME" whoami | grep -q bob@example.com
ok "bob authenticated"

# --- 4. Bob searches --------------------------------------------------------
step "4. Bob lists the registry catalog"
run_cli "$BOB_HOME" search | tee /tmp/m1-search.log
grep -q "mcp/team-pay/echo" /tmp/m1-search.log
ok "echo MCP visible in catalog"

# --- 5. Bob mints an install token directly via API --------------------------
step "5. Bob mints an install token (verifies authz)"
TOKEN=$(curl -fsS -X POST "$PORTAL_URL/api/v1/install-tokens" \
  -H "Authorization: Bearer $(jq -r .token "$BOB_HOME/.config/kai/config.json")" \
  -H "Content-Type: application/json" \
  -d '{"kind":"mcp","namespace":"team-pay","name":"echo"}' | jq -r .token)
test -n "$TOKEN"
ok "token minted: ${TOKEN:0:8}…"

# --- 6. Bob installs into Cursor + Codex + Claude (in throwaway HOME) -------
step "6. Bob runs kai install into Cursor + Codex + Claude"
mkdir -p "$BOB_HOME/.cursor" "$BOB_HOME/.codex" "$BOB_HOME/.claude"
run_cli "$BOB_HOME" install mcp/team-pay/echo@${SEMVER}
test -s "$BOB_HOME/.cursor/mcp.json"
test -s "$BOB_HOME/.codex/config.toml"
# Claude Code reads user-scope MCP servers from ~/.claude.json top-level
# `mcpServers` (per https://code.claude.com/docs/en/mcp.md#user-scope), not
# from ~/.claude/settings.json.
test -s "$BOB_HOME/.claude.json"
jq -e '.mcpServers["team-pay-echo"]._managed_by == "kai"' \
  "$BOB_HOME/.claude.json" >/dev/null
ok "wrote cursor mcp.json, codex config.toml, claude .claude.json"

step "7. Verify config files round-trip cleanly"
echo "  Cursor mcp.json (excerpt):"
sed 's/^/    /' "$BOB_HOME/.cursor/mcp.json" | head -15
echo "  Codex config.toml (excerpt):"
sed 's/^/    /' "$BOB_HOME/.codex/config.toml" | head -15
jq -e '.mcpServers["team-pay-echo"]._managed_by == "kai"' "$BOB_HOME/.cursor/mcp.json" >/dev/null
ok "managed_by=kai marker present"

# --- 8. Launch echo MCP exactly the way Cursor would ------------------------
step "8. Launch echo MCP and verify it responds to JSON-RPC"
CMD=$(jq -r '.mcpServers["team-pay-echo"].command' "$BOB_HOME/.cursor/mcp.json")
ARGS=$(jq -r '.mcpServers["team-pay-echo"].args | join(" ")' "$BOB_HOME/.cursor/mcp.json")
echo "  invoking: $CMD $ARGS"
RESP=$(printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"message":"e2e ok"}}}' \
  | ($CMD $ARGS 2>/dev/null) | tail -1)
echo "  response: $RESP"
echo "$RESP" | jq -e '.result.content[0].text == "e2e ok"' >/dev/null
ok "echo MCP returned expected payload"

# --- 9. Sync (with no subscriptions: should drop managed entries that the user
#       isn't subscribed to — proving reconcile-down works.) -----------------
step "9. kai sync — first run with no subscriptions removes orphans"
run_cli "$BOB_HOME" sync | tee /tmp/m1-sync.log
grep -q "removed" /tmp/m1-sync.log
ok "sync reconciled IDE down to the empty subscription set"

# Re-install the echo MCP so the rest of the test has something to work with.
run_cli "$BOB_HOME" install mcp/team-pay/echo@${SEMVER} >/dev/null

# --- 10. Skill round-trip ----------------------------------------------------
step "10. Alice publishes skill/team-fe/hello-world@${SEMVER} (--from-dir)"
run_cli "$ALICE_HOME" publish "skill/team-fe/hello-world@${SEMVER}" \
  --from-dir "$ROOT/examples/skill-hello-world" \
  --visibility internal --team t_frontend | tee /tmp/m1-skill-publish.log
grep -q "Published skill/team-fe/hello-world@${SEMVER}" /tmp/m1-skill-publish.log
ok "skill publish acknowledged"

step "11. Bob installs the skill into Cursor + Codex + Claude"
run_cli "$BOB_HOME" install "skill/team-fe/hello-world@${SEMVER}"
SKILL_CURSOR="$BOB_HOME/.cursor/skills-cursor/team-fe/hello-world"
SKILL_CODEX="$BOB_HOME/.codex/skills/team-fe/hello-world"
SKILL_CLAUDE="$BOB_HOME/.claude/skills/team-fe/hello-world"
test -f "$SKILL_CURSOR/SKILL.md"
test -f "$SKILL_CURSOR/scripts/greeting.sh"
test -f "$SKILL_CURSOR/.kai-managed.json"
test -f "$SKILL_CODEX/SKILL.md"
test -f "$SKILL_CODEX/.kai-managed.json"
test -f "$SKILL_CLAUDE/SKILL.md"
test -f "$SKILL_CLAUDE/.kai-managed.json"
ok "skill materialized in all three IDE skill roots"

step "12. Marker and content checks"
jq -e '.managed_by == "kai" and .kind == "skill"' \
  "$SKILL_CURSOR/.kai-managed.json" >/dev/null
jq -e --arg sv "$SEMVER" '.semver == $sv' \
  "$SKILL_CURSOR/.kai-managed.json" >/dev/null
grep -q "Hello World Skill" "$SKILL_CURSOR/SKILL.md"
# greeting.sh must remain executable through the tar round-trip
test -x "$SKILL_CURSOR/scripts/greeting.sh"
GREETING=$("$SKILL_CURSOR/scripts/greeting.sh" e2e)
test "$GREETING" = "hello from kai skill: e2e"
ok "marker valid, SKILL.md content present, greeting.sh runs"

step "13. Bob uninstalls the skill"
run_cli "$BOB_HOME" uninstall "skill/team-fe/hello-world"
test ! -d "$SKILL_CURSOR"
test ! -d "$SKILL_CODEX"
test ! -d "$SKILL_CLAUDE"
ok "skill directories removed cleanly"

# --- 14. Subscriptions feed -> sync auto-installs ----------------------------
step "14. Bob subscribes to the echo MCP (cursor only) and the hello-world skill (any)"
# Wipe any leftover managed entries from earlier steps so sync starts clean.
run_cli "$BOB_HOME" uninstall mcp/team-pay/echo >/dev/null
run_cli "$BOB_HOME" subscribe "mcp/team-pay/echo" --ide cursor
run_cli "$BOB_HOME" subscribe "skill/team-fe/hello-world" --ide any
run_cli "$BOB_HOME" subscriptions | tee /tmp/m1-subs.log
grep -q "mcp/team-pay/echo" /tmp/m1-subs.log
grep -q "skill/team-fe/hello-world" /tmp/m1-subs.log
ok "subscriptions visible via API"

step "15. Bob runs sync; subscribed packages are auto-installed"
run_cli "$BOB_HOME" sync | tee /tmp/m1-sync2.log
grep -q "mcp mcp/team-pay/echo -> installed" /tmp/m1-sync2.log
grep -q "skill skill/team-fe/hello-world -> installed" /tmp/m1-sync2.log
# echo MCP must land in cursor (subscribed) but NOT in codex (not subscribed)
jq -e '.mcpServers["team-pay-echo"]._managed_by == "kai"' \
  "$BOB_HOME/.cursor/mcp.json" >/dev/null
! grep -q "team-pay-echo" "$BOB_HOME/.codex/config.toml"
# Skill subscribed as "any" must land in both
test -f "$BOB_HOME/.cursor/skills-cursor/team-fe/hello-world/SKILL.md"
test -f "$BOB_HOME/.codex/skills/team-fe/hello-world/SKILL.md"
ok "sync materialized the right set per IDE scope"

step "16. Bob unsubscribes the skill; sync removes it everywhere"
run_cli "$BOB_HOME" unsubscribe "skill/team-fe/hello-world" --ide any
run_cli "$BOB_HOME" sync | tee /tmp/m1-sync3.log
grep -q "skill team-fe/hello-world -> removed" /tmp/m1-sync3.log
test ! -d "$BOB_HOME/.cursor/skills-cursor/team-fe/hello-world"
test ! -d "$BOB_HOME/.codex/skills/team-fe/hello-world"
test ! -d "$BOB_HOME/.claude/skills/team-fe/hello-world"
ok "unsubscribed skill cleaned up by sync (cursor + codex + claude)"

# --- 17. mcp-registry MCP-spec compatibility ---------------------------------
step "17. mcp-registry: /v0/servers and /v0/servers/:ns/:name/versions"
curl -fsS "$MCP_REGISTRY_URL/.well-known/mcp-registry" \
  | jq -e '.endpoints | index("/v0/servers/{namespace}/{name}/versions") != null' >/dev/null
curl -fsS "$MCP_REGISTRY_URL/v0/servers" \
  | jq -e '.servers | map(.name) | index("team-pay/echo") != null' >/dev/null
curl -fsS "$MCP_REGISTRY_URL/v0/servers/team-pay/echo/versions" | tee /tmp/m1-mcp-versions.json
jq -e --arg sv "$SEMVER" '.versions | map(.version) | index($sv) != null' \
  /tmp/m1-mcp-versions.json >/dev/null
jq -e '.versions[0].status == "published"' /tmp/m1-mcp-versions.json >/dev/null
ok "mcp-registry exposes versions endpoint with correct payload"

# Negative test: 404 for unknown server
HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" \
  "$MCP_REGISTRY_URL/v0/servers/team-pay/does-not-exist/versions")
test "$HTTP_CODE" = "404"
ok "unknown-server versions endpoint returns 404"

# --- 18. skills-registry: agentskills.io v1 read paths -----------------------
step "18. skills-registry: list / detail / versions / manifest endpoints"
curl -fsS "$SKILLS_REGISTRY_URL/.well-known/skills-registry" \
  | jq -e '.contract == "agentskills.io/v1"' >/dev/null
curl -fsS "$SKILLS_REGISTRY_URL/.well-known/skills-registry" \
  | jq -e '.endpoints | index("/skills/v1/skills/{namespace}/{name}/{version}/archive") != null' >/dev/null
ok "/.well-known advertises agentskills.io v1 contract"

curl -fsS "$SKILLS_REGISTRY_URL/skills/v1/skills" \
  | jq -e '.skills | map(.name) | index("team-fe/hello-world") != null' >/dev/null
ok "/skills/v1/skills lists hello-world"

curl -fsS "$SKILLS_REGISTRY_URL/skills/v1/skills/team-fe/hello-world" \
  | jq -e --arg sv "$SEMVER" '.version == $sv' >/dev/null
ok "/skills/v1/skills/team-fe/hello-world returns latest version"

curl -fsS "$SKILLS_REGISTRY_URL/skills/v1/skills/team-fe/hello-world/versions" \
  | tee /tmp/m1-skill-versions.json >/dev/null
jq -e --arg sv "$SEMVER" '.versions | map(.version) | index($sv) != null' \
  /tmp/m1-skill-versions.json >/dev/null
jq -e '.versions[0].status == "published"' /tmp/m1-skill-versions.json >/dev/null
ok "/versions returns history including the freshly-published row"

curl -fsS "$SKILLS_REGISTRY_URL/skills/v1/skills/team-fe/hello-world/${SEMVER}/manifest" \
  | jq -e '.manifest.name == "hello-world"' >/dev/null
ok "/manifest returns SKILL frontmatter"

# --- 19. skills-registry archive endpoint serves the tarball -----------------
step "19. skills-registry: /archive 302s to a working presigned URL"
ARCHIVE_URL="$SKILLS_REGISTRY_URL/skills/v1/skills/team-fe/hello-world/${SEMVER}/archive"
TARBALL_TMP=$(mktemp -t m1-skill-tarball-XXXXXX.tgz)
# -L follows the 302; the response should be the tarball bytes.
curl -fsSL -o "$TARBALL_TMP" "$ARCHIVE_URL"
test -s "$TARBALL_TMP"
tar -tzf "$TARBALL_TMP" | grep -Eq '(^|/)SKILL\.md$'
ok "archive 302 → presigned URL → tarball contains SKILL.md"
rm -f "$TARBALL_TMP"

# Negative tests: unknown skill, unknown version
HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" \
  "$SKILLS_REGISTRY_URL/skills/v1/skills/team-fe/does-not-exist/versions")
test "$HTTP_CODE" = "404"
HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" \
  "$SKILLS_REGISTRY_URL/skills/v1/skills/team-fe/hello-world/9.9.9/archive")
test "$HTTP_CODE" = "404"
ok "unknown skill and unknown version return 404"

# Direct publish must fail with 405-and-a-hint (single source of truth).
HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" -X POST \
  -H "Authorization: Bearer ${BOB_TOKEN:-x}" \
  "$SKILLS_REGISTRY_URL/skills/v1/skills/team-fe/hello-world/versions")
# 401 (no token) or 405 (auth + method-not-allowed) are both acceptable —
# both prove direct write is gated.
test "$HTTP_CODE" = "401" -o "$HTTP_CODE" = "405"
ok "direct POST /versions is refused (got $HTTP_CODE)"

printf "\n\033[1;32m============== M1 e2e PASSED ==============\033[0m\n"
