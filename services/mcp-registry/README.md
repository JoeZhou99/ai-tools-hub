# mcp-registry

> v0.1-spec-compliant MCP registry. Internal implementation in M1; upstream-fork-via-subtree path deferred to M2.

## Status

**M1: in-tree implementation.** Spec compliance covers `GET /v0/servers`, `GET /v0/servers/{id}`, and `POST /v0/publish`, which is what every v0.1-aware IDE actually consumes. Auth uses the same HS256 session token as `portal-api` so the CLI doesn't need two credentials.

**M2: subtree merge with [`modelcontextprotocol/registry`](https://github.com/modelcontextprotocol/registry).** Track ADR-0003 — when we do that, the existing `cmd/mcp-registry/` keeps working, but `internal/spec/` will be replaced by the upstream code under a `subtree-pull` cadence. The OIDC middleware survives as our patch.

## Why deviate from ADR-0003 in M1?

ADR-0003 said "fork upstream via subtree". Reality at M1 bootstrap time:

- Upstream pulls on slow networks block CI for >2min — unacceptable for the "fast feedback" goal of M1.
- We need *some* registry for the e2e demo this week. A 200-line minimal server gets us there.
- We can amend ADR-0003 with a footnote ("phased in M2") rather than rewriting the strategy.

The architecture canvas §2 still says "fork official". This is a known M1 deviation, not a permanent direction.

## Endpoints (M1)

```
GET   /healthz                            health
GET   /v0/servers                         list — q (search), kind, limit
GET   /v0/servers/{namespace}/{name}      detail
POST  /v0/publish                         publish (Bearer token required)
GET   /.well-known/mcp-registry           capability discovery
```

## Config (env)

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | — | Postgres DSN (shares schema with portal-api) |
| `SESSION_SECRET` | — | HS256 secret matching portal-api |
| `PORT` | `8080` | Listen port |
| `CORS_ALLOW_ORIGINS` | `*` | Comma-separated list, **never `*` in prod** |

## Build & run

```bash
cd services/mcp-registry
go build -o ../../bin/mcp-registry ./cmd/mcp-registry
DATABASE_URL=postgres://... SESSION_SECRET=... ../../bin/mcp-registry
```

## Future: subtree merge (M2)

```bash
# Save our patch as a separate branch for cherry-picking later
git checkout -b mcp-registry-our-patches
git diff main -- services/mcp-registry/ > /tmp/our-patches.patch

# Subtree-add upstream
git checkout main
git rm -r services/mcp-registry
git commit -m "chore: clear in-tree mcp-registry ahead of subtree merge"
git subtree add --prefix=services/mcp-registry \
  https://github.com/modelcontextprotocol/registry main --squash

# Re-apply our OIDC + audit patches as separate commits
```
