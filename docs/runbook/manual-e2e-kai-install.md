# Manual e2e verification: `kai install` for Cursor and Claude Code

This runbook walks through every command needed to manually verify that `kai install` puts MCP servers and Agent Skills in the right place for both clients at both scopes, and that each install **actually loads and runs** inside the target client. It exercises the same 4 cells covered by ADR-0011:

| Client | user scope | project scope |
|---|---|---|
| Claude Code | `~/.claude.json` + `~/.claude/skills/` | `<repo>/.mcp.json` + `<repo>/.claude/skills/` |
| Cursor | `~/.cursor/mcp.json` + `~/.cursor/skills/` | `<repo>/.cursor/mcp.json` + `<repo>/.cursor/skills/` |

Each step has a copy-pasteable command and the expected output you should see. If something doesn't match, see [Troubleshooting](#troubleshooting) at the end.

---

## 0. Prerequisites

```bash
# Tools (versions tested against):
kai version         # see "Install kai" below
claude --version    # Claude Code 2.1.x or newer
docker --version    # 24+
node --version      # 20+, for portal-web
```

### Install kai

Two paths — pick one:

```bash
# (a) Use the published internal CDN build (recommended for verifying release artifacts):
curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | bash

# (b) Build from this repo (for local dev when you've edited the CLI):
go build -o /tmp/kai ./cli/kai/cmd/kai && sudo install /tmp/kai /usr/local/bin/kai
```

Cursor doesn't have a CLI flag we can drive headlessly, so its verification is filesystem-based. Claude Code has `claude -p` (non-interactive) which we use as the live test harness.

You will need a Feishu (Lark) account that the configured app trusts. The seeded local stack uses the app credentials in `deploy/local/.env`; rotate those if they leak.

---

## 1. Bring up the local stack (Feishu auth, production-shape)

Compose defaults to `AUTH_MODE=feishu`. Two side notes:

- `FEISHU_APPROVAL_ENABLED` defaults to `false`. Set it to `true` only when running against a Feishu tenant where you've manually created the publish-approval template — local sandbox tenants reject the bootstrap call.
- The Feishu redirect URI is `http://localhost:3000/api/portal/auth/feishu/callback`, which means portal-web must be reachable at `localhost:3000`. We start it in step 1c.

### 1a. Fill `deploy/local/.env`

```bash
# Required to enable Feishu OAuth on portal-api startup
cat > deploy/local/.env <<'EOF'
FEISHU_APP_ID=<your-feishu-app-id>
FEISHU_APP_SECRET=<your-feishu-app-secret>
FEISHU_REDIRECT_URI=http://localhost:3000/api/portal/auth/feishu/callback
PORTAL_WEB_URL=http://localhost:3000
EOF
```

If you only have a sandbox tenant or no Feishu app at all, jump to [Annex A: Dev-mode (CI/unattended)](#annex-a-dev-mode-ciunattended).

### 1b. Start the stack

```bash
docker compose -f deploy/local/docker-compose.yml up -d --build
# expect: portal-api logs "feishu oauth enabled" and "listening" with auth_mode=feishu
docker compose -f deploy/local/docker-compose.yml logs --tail=5 portal-api
curl -sf http://localhost:8080/healthz   # {"status":"ok"}
```

The compose file does NOT bind postgres to host port 5432 — services talk over the internal docker network. For host-side psql:

```bash
docker compose -f deploy/local/docker-compose.yml exec postgres \
  psql -U postgres -d ai_tools_hub
```

### 1c. Start portal-web on the host

portal-web is a Next.js app and is not yet containerized; run it on the host so the dev loop stays fast. Use a separate terminal because `npm run dev` is foreground:

```bash
cd services/portal-web
npm install     # first time only
PORTAL_API_URL=http://localhost:8080 npm run dev
# wait until you see "✓ Ready in <time>" — portal-web is now on http://localhost:3000
```

Sanity-probe from another shell:

```bash
curl -sI http://localhost:3000/login | head -1   # expect: HTTP/1.1 200 OK
```

---

## 2. Build and authenticate kai (Feishu OAuth)

```bash
go build -o /tmp/kai ./cli/kai/cmd/kai

/tmp/kai login
# expect:
#   Open this URL in your browser:
#     http://localhost:3000/cli/authorize?device_code=...&user_code=...
#   If the page asks, the verification code is: <UCODE>
#   Waiting for approval (poll every 2s for up to 600s)…
```

`kai login` blocks while polling. **In your browser**:

1. Open the printed `/cli/authorize?...` URL.
2. It redirects to `/login`. Click **Sign in with Feishu**, complete the OAuth handshake on `open.feishu.cn`.
3. You're returned to `/cli/authorize`. Verify the displayed user code matches the one CLI printed, then click **Authorize**.
4. The CLI prints `Logged in as <your-email> (token expires …)` and exits 0.

Verify identity:

```bash
/tmp/kai whoami
# expect: <your-email>  user_id=u_...  registry=http://localhost:8080  expires=...

/tmp/kai search "" | head -5
# expect a table including mcp/team-pay/echo and skill/team-fe/hello-world
```

The two packages are seeded by `portal-api` on startup and are the demo artifacts used below.

---

## 3. Baseline: capture pre-install doctor state

```bash
/tmp/kai doctor
```

Expected: every IDE prints `[user]` and `[project]` blocks. `managed:` lists whatever you already had installed; `(none)` if it's a fresh setup. `Skill drift:` reports `ok (no drift)` or `(no kai-managed skills found)`.

---

## 4. User-scope: install MCP into Cursor + Claude Code

```bash
# --scope user writes to ~/.cursor/mcp.json and ~/.claude.json.
# We pass --yes to skip the project-scope confirmation prompt; user scope
# doesn't prompt either way, but --yes is harmless.
/tmp/kai install mcp/team-pay/echo --scope user --ide cursor,claude --yes
```

Expected output:
```
  cursor: registered "team-pay-echo" in /Users/<you>/.cursor/mcp.json
  claude: registered "team-pay-echo" in /Users/<you>/.claude.json
```

Verify the entries landed with the kai management marker:
```bash
python3 -c "import json,os; d=json.load(open(os.path.expanduser('~/.cursor/mcp.json'))); print(json.dumps(d['mcpServers']['team-pay-echo'], indent=2))"
python3 -c "import json,os; d=json.load(open(os.path.expanduser('~/.claude.json'))); print(json.dumps(d['mcpServers']['team-pay-echo'], indent=2))"
```

Both should contain `"_managed_by": "kai"` and `"_kai_source": "registry/mcp/team-pay/echo@1.0.1"`.

---

## 5. User-scope: install Skill into Cursor + Claude Code

```bash
/tmp/kai install skill/team-fe/hello-world --scope user --ide cursor,claude --yes
```

Expected output:
```
  cursor: extracted to /Users/<you>/.cursor/skills/team-fe-hello-world
  claude: extracted to /Users/<you>/.claude/skills/team-fe-hello-world
```

Note the **flat** directory name `team-fe-hello-world`, not `team-fe/hello-world`. Claude Code and Cursor both auto-discover skills exactly one level under the root (per [code.claude.com/docs/en/skills](https://code.claude.com/docs/en/skills) and [cursor.com/docs/skills](https://cursor.com/docs/skills)), so kai flattens `<ns>/<name>` into `<ns>-<name>`.

Confirm the layout:
```bash
ls ~/.claude/skills/team-fe-hello-world/
# expect: SKILL.md, manifest.json, scripts/, .kai-managed.json

cat ~/.claude/skills/team-fe-hello-world/SKILL.md | head -10
# expect: YAML frontmatter with name: hello-world and a description
```

---

## 6. User-scope: prove Claude Code actually loaded both

This is the moment where filesystem layout becomes runtime behavior.

### 6a. MCP tool is callable

```bash
cd /tmp   # anywhere outside the repo, so project scope isn't involved
claude --permission-mode bypassPermissions -p \
  'Call the mcp__team-pay-echo__echo tool with the exact message "kai-user-scope-MCP-works". Then print just the verbatim string returned by the tool, nothing else.'
```

Expected output (one line):
```
kai-user-scope-MCP-works
```

If you see this, Claude Code has spawned the MCP server (`docker run --rm -i ai-tools-hub/mcp-echo:1.0.1`), invoked the `echo` tool, and round-tripped the result.

### 6b. Skill loads and its bundled script runs

```bash
cd /tmp
claude --permission-mode bypassPermissions -p \
  'Invoke the team-fe-hello-world skill. Follow its instructions exactly. Print the skill output verbatim.'
```

Expected output:
```
hello from kai skill: world
```

That string comes from `~/.claude/skills/team-fe-hello-world/scripts/greeting.sh`. The agent only sees it because (a) the skill discovery walk found `SKILL.md`, (b) the frontmatter described what the skill does, (c) the body told the agent to invoke the bundled script.

### 6c. (Optional) Spot-check what skills Claude can see

```bash
cd /tmp
claude -p 'List every skill currently available. One bullet per skill, name only.'
```

`team-fe-hello-world` should appear in the list. Other bundled and personal skills will too — that's expected.

---

## 7. User-scope: Cursor verification (filesystem only)

Cursor has no headless CLI to ask "what's loaded", so we verify the layout matches what its docs say it auto-loads:

```bash
# MCP entries: docs.cursor.com/context/model-context-protocol
cat ~/.cursor/mcp.json | python3 -m json.tool | head -20

# Skill discovery: cursor.com/docs/skills
ls ~/.cursor/skills/team-fe-hello-world/SKILL.md
```

To confirm in the Cursor app: open the Cursor settings → MCP, then look for `team-pay-echo` in the server list. Open a chat and type `/team-fe-hello-world` — the skill should be in the slash-command list.

---

## 8. Project-scope: create a fresh repo and install both

```bash
rm -rf /tmp/kai-project-demo
mkdir -p /tmp/kai-project-demo && cd /tmp/kai-project-demo && git init -q

/tmp/kai install mcp/team-pay/echo --scope project --ide cursor,claude --yes
# expect:
#   cursor: registered "team-pay-echo" in /tmp/kai-project-demo/.cursor/mcp.json
#   claude: registered "team-pay-echo" in /tmp/kai-project-demo/.mcp.json

/tmp/kai install skill/team-fe/hello-world --scope project --ide cursor,claude --yes
# expect:
#   cursor: extracted to /tmp/kai-project-demo/.cursor/skills/team-fe-hello-world
#   claude: extracted to /tmp/kai-project-demo/.claude/skills/team-fe-hello-world
```

Notice the path divergence: Claude Code uses `<repo>/.mcp.json` (its official project-scope MCP file), Cursor uses `<repo>/.cursor/mcp.json`. Each adapter writes the vendor's documented path; nothing is shared. See [docs.claude.com/en/docs/claude-code/mcp](https://docs.claude.com/en/docs/claude-code/mcp) and [docs.cursor.com/context/model-context-protocol](https://docs.cursor.com/context/model-context-protocol).

Verify the on-disk tree:
```bash
find /tmp/kai-project-demo -type f -not -path '*/.git/*' | sort
```

You should see exactly these files (plus the marker JSONs):
```
.claude/skills/team-fe-hello-world/.kai-managed.json
.claude/skills/team-fe-hello-world/manifest.json
.claude/skills/team-fe-hello-world/scripts/greeting.sh
.claude/skills/team-fe-hello-world/SKILL.md
.cursor/mcp.json
.cursor/skills/team-fe-hello-world/.kai-managed.json
.cursor/skills/team-fe-hello-world/manifest.json
.cursor/skills/team-fe-hello-world/scripts/greeting.sh
.cursor/skills/team-fe-hello-world/SKILL.md
.mcp.json
```

---

## 9. Project-scope: prove Claude Code reads `.mcp.json` and `.claude/skills/`

Launch Claude Code **from inside** `/tmp/kai-project-demo`. The current working directory is what makes it pick up project-scope config — `claude` from `/tmp` would only see user-scope.

```bash
cd /tmp/kai-project-demo
claude --permission-mode bypassPermissions -p \
  'Two questions:
   1. Read .mcp.json in the current directory. List the mcpServer names declared there.
   2. Call mcp__team-pay-echo__echo with the message "project-scope-MCP-via-mcp-json". Print only what the tool returns.'
```

Expected:
```
1. mcpServers declared in `.mcp.json`: team-pay-echo
2. project-scope-MCP-via-mcp-json
```

And the skill:
```bash
cd /tmp/kai-project-demo
claude --permission-mode bypassPermissions -p \
  'Invoke the team-fe-hello-world skill and pass "project-scope-skill-works" as its argument. Print only the script output verbatim.'
```

Expected:
```
hello from kai skill: project-scope-skill-works
```

The first prompt proves the MCP server reachable through Claude Code is the one declared in the project's `.mcp.json` (not a coincidental user-scope copy — Claude Code will note in its response when both exist). The second proves the project-scope `SKILL.md` was discovered and its bundled script ran.

---

## 10. Project-scope: Cursor verification

```bash
ls /tmp/kai-project-demo/.cursor/mcp.json
ls /tmp/kai-project-demo/.cursor/skills/team-fe-hello-world/SKILL.md
```

To confirm in the Cursor app, open the folder `/tmp/kai-project-demo` as a workspace. Its MCP settings should show `team-pay-echo` as a workspace-level server; the slash command list should include `/team-fe-hello-world`.

---

## 11. Doctor: cross-cutting report

```bash
cd /tmp/kai-project-demo
/tmp/kai doctor
```

Expected highlights:
```
IDEs:
  cursor:
    detected: true
    [user]
      managed:    [... team-pay-echo]
    [project]
      mcp config: /tmp/kai-project-demo/.cursor/mcp.json
      managed:    [team-pay-echo]
      skills:     /tmp/kai-project-demo/.cursor/skills
  claude:
    detected: true
    [user]
      managed:    [... team-pay-echo]
    [project]
      mcp config: /tmp/kai-project-demo/.mcp.json
      managed:    [team-pay-echo]
      skills:     /tmp/kai-project-demo/.claude/skills
  codex:
    skills flag: enabled (default ...)
    [project]
      skills:     /tmp/kai-project-demo/.agents/skills (experimental ...)

Skill drift:
  [user]: ok (no drift)
  [project]: ok (no drift)
```

`Skill drift` is the kai-specific check that all native copies of the same skill carry the same `artifact_sha`. A `DRIFT across N copies` row would indicate someone hand-edited one of the SKILL.md files or that an install was partial.

---

## 12. Uninstall + cleanup

```bash
# Project scope
cd /tmp/kai-project-demo
/tmp/kai uninstall mcp/team-pay/echo --scope project --ide cursor,claude --yes
/tmp/kai uninstall skill/team-fe/hello-world --scope project --ide cursor,claude --yes
rm -rf /tmp/kai-project-demo

# User scope
cd /tmp
/tmp/kai uninstall mcp/team-pay/echo --scope user --ide cursor,claude --yes
/tmp/kai uninstall skill/team-fe/hello-world --scope user --ide cursor,claude --yes

# (Optional) restore .env, take stack down
cd <repo>/ai-tools-hub
test -f deploy/local/.env.bak && mv deploy/local/.env.bak deploy/local/.env
docker compose -f deploy/local/docker-compose.yml down
```

---

## Troubleshooting

**`kai install` says it wrote files but `claude -p` can't see the skill.** Almost always a layout problem. Confirm the path matches `~/.claude/skills/<flat-name>/SKILL.md` — a leading `<namespace>/` directory will be silently ignored by Claude Code's auto-discovery.

**MCP tool name format.** Claude Code exposes MCP tools as `mcp__<server-name>__<tool-name>`. The server name in our case is `team-pay-echo` (kai joins `<ns>-<name>`), so the tool is `mcp__team-pay-echo__echo`. If you ask "call echo", Claude will pick it.

**`5432 already in use` when starting compose.** Some other project is binding host 5432. Our compose deliberately doesn't publish 5432 to the host (see comment in `deploy/local/docker-compose.yml`); if you still see this error, an old container is leftover — `docker ps | grep 5432` will name it.

**`portal-api` exits with a Feishu approval 4xx.** Only happens when `FEISHU_APPROVAL_ENABLED=true` is set against a tenant that doesn't trust the bootstrap call (most sandbox tenants). Default in compose is `false`. Override only against a real tenant where you've pre-created the approval template.

**`go: go.mod requires go >= 1.24` when building portal-api image.** The Dockerfiles under `services/*/Dockerfile` use `golang:1.24-alpine`; if you see 1.23 in the error, your local docker has a cached old image — `docker compose -f deploy/local/docker-compose.yml build --no-cache portal-api`.

**Feishu OAuth fails with "invalid_redirect_uri".** The URI registered on `open.feishu.cn` must match `FEISHU_REDIRECT_URI` in `.env` byte-for-byte, including scheme, port, and trailing path. If you changed the URI, update both sides.

**`/cli/authorize` 500s.** Almost always portal-web couldn't reach portal-api. Check that `PORTAL_API_URL=http://localhost:8080` was set when you ran `npm run dev`, and that `curl http://localhost:8080/healthz` returns ok.

**`kai install --scope project` fails outside a repo.** That's by design — project scope resolves via `.git` ancestor lookup. Either `cd` into a repo or pass `--scope user`.

---

## Annex A: Dev-mode (CI / unattended)

For CI runs or smoke tests where no human can click Authorize, override the auth mode at compose time:

```bash
AUTH_MODE=dev docker compose -f deploy/local/docker-compose.yml up -d --build
```

Then sign in with the dev-only flag, which skips the browser entirely:

```bash
/tmp/kai login --dev-email alice@example.com --dev-name "Alice"
# expect: Logged in as alice@example.com (token expires ...)
```

Everything from step 3 onward works identically; the only difference is no portal-web is required (the device-code verification URI degrades to a portal-api-served stub at `/auth/device/dev`). The CI lane in this repo's `.github/workflows/e2e.yml` (planned for M2) uses exactly this path.

Do **not** ship dev-mode credentials to anything user-facing — the server trusts the email field as-is.
