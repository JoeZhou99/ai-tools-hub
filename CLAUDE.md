This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build System

This repo uses **two supported build paths**:

1. **`go build` / `go.work`** — fast incremental builds for daily dev loop
2. **`bazel build //...`** — hermetic, reproducible; authoritative in CI

Always keep both paths working. Run `bazel run //:gazelle` after adding/removing Go imports to keep BUILD files in sync.

### Common commands

```bash
# Build
go build -o bin/kai ./cli/kai/cmd/kai           # fast dev build for kai CLI
bazel build //...                                # full hermetic build
bazel build //cli/kai/cmd/kai                    # single target

# Test
bazel test //...                                 # all tests (exit 4 = no tests is OK)

# Lint & format
tools/format.sh                                  # auto-format (buildifier, gofmt, prettier)
bazel run //:lint -- --fail-fast                 # all linters
bazel run //tools/lint:go                        # golangci-lint only
bazel run //tools/lint:web                       # biome (TS/JSON) only

# Dependency hygiene
bazel run //:gazelle                             # sync BUILD files from Go imports
bash tools/check-bazel-deps.sh                   # verify aggregator go.mod is in sync

# Local stack
docker compose -f deploy/local/docker-compose.yml up -d --build

# E2E
./tools/e2e-m1.sh
```

### Portal Web (Next.js — outside Bazel)

```bash
cd services/portal-web
npm install
PORTAL_API_URL=http://localhost:8080 npm run dev
```

## Architecture

**ai-tools-hub** is an enterprise registry, portal, and CLI for sharing MCP servers and Agent Skills.

### Components

| Path | Language | Role |
|---|---|---|
| `cli/kai` | Go | Single-binary CLI: login/search/install/publish/sync/doctor; writes Cursor/Codex/Claude IDE configs |
| `services/portal-api` | Go (Echo) | BFF: search, publish, OIDC auth, approvals, subscriptions, audit |
| `services/mcp-registry` | Go | MCP Registry v0.1-spec read API + JWT-gated publish |
| `services/skills-registry` | Go | Skills registry compatible with agentskills.io |
| `services/portal-web` | TypeScript (Next.js 15) | Browser UI: catalog search, detail view, version history |
| `services/publish-pipeline` | Python | Argo Workflows: scan, sign, SBOM, gate |
| `packages/go-common` | Go | Shared: auth, errors, logging, objstore, version |

### Request flow

```
kai CLI  →  portal-api (:8080)  →  mcp-registry (:8081)
                                →  skills-registry (:8082)
                                →  Postgres 16 + MinIO
IDE reads config files written by kai
```

### Dependency management

Go dependencies are managed via a **single aggregator** at `tools/bazel-deps/go.mod` (union of all direct deps across services). This is required because Gazelle 0.50 only allows one `go_deps.from_file`. After changing deps in any service's `go.mod`, update the aggregator and run `check-bazel-deps.sh`.

## Conventions

### Commits (Conventional Commits)

`<type>(<scope>): <description>`

Valid scopes: `cli`, `portal-api`, `portal-web`, `mcp-registry`, `skills-registry`, `publish-pipeline`, `proto`, `deploy`, `docs`, `bazel`, `ci`

### Architecture changes

Any change introducing a new service, public API change, new language, or auth/signing change **requires an ADR** in `docs/adr/` to land before code.

### PRs

Squash-merge to main. Keep PRs under ~400 lines. One CODEOWNER approval required.

## Local auth

The local stack runs with `AUTH_MODE=dev` — no IdP required.

```bash
kai login --dev-email alice@example.com --dev-name "Alice"
```
