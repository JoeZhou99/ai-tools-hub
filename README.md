# ai-tools-hub

> Enterprise registry, portal & CLI for sharing **MCP servers** and **Agent Skills** across Cursor / Claude Code / Codex / Copilot.

[![status](https://img.shields.io/badge/status-M2-brightgreen)]() [![bazel](https://img.shields.io/badge/build-Bazel%207-blue)]() [![license](https://img.shields.io/badge/license-Apache--2.0-green)](LICENSE)

`ai-tools-hub` is the in-house platform that lets every engineer **discover, install, publish and govern** Model Context Protocol (MCP) servers and Agent Skills, regardless of which AI coding IDE they prefer. It separates two concerns that are usually conflated in vendor docs: *cataloging* an MCP/Skill once (with provenance, signing, approvals) and *deploying* it to whichever client(s) the user actually runs.

---

## Install `kai`

`kai` is the single-binary CLI everyone uses day-to-day. It's distributed from the internal CDN — no Homebrew, no `go install`, no compilation.

```bash
curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | bash
```

| | |
|---|---|
| **Requires** | Internal network or VPN. |
| **Platforms** | macOS (Apple Silicon & Intel) · Linux (x86_64 & arm64). |
| **Installs to** | `/usr/local/bin/kai` if writable, else `~/.local/bin/kai`. |
| **Upgrades** | Re-run the same command, or wait — `kai` itself nudges on stale versions (24h-cached, non-blocking). |
| **Pin a version** | `… \| KAI_VERSION=v0.1.0 bash` |
| **Uninstall** | `curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/uninstall.sh \| bash` |

See [`cli/kai/README.md`](cli/kai/README.md) for the full command surface, and [`.goreleaser.yaml`](.goreleaser.yaml) + [`cli/kai/scripts/release.sh`](cli/kai/scripts/release.sh) if you're cutting a release.

---

## Architecture

Three components — the CLI on each developer's laptop, the platform services, and the IDEs that ultimately consume what's installed:

```mermaid
flowchart LR
  subgraph laptop["Developer laptop"]
    direction TB
    KAI["kai CLI<br/>(Go, single binary)"]
    subgraph clients["AI clients"]
      direction LR
      CURSOR[Cursor]
      CLAUDE["Claude Code"]
      CODEX[Codex CLI]
    end
    subgraph onDisk["IDE config on disk"]
      direction TB
      USER["user scope<br/>~/.cursor/, ~/.claude/, ~/.codex/"]
      PROJ["project scope<br/>&lt;repo&gt;/.cursor/, .claude/, .mcp.json"]
    end
    KAI -->|writes managed entries| USER
    KAI -->|writes managed entries| PROJ
    CURSOR --> USER
    CURSOR --> PROJ
    CLAUDE --> USER
    CLAUDE --> PROJ
    CODEX --> USER
    CODEX --> PROJ
  end

  subgraph platform["Platform (docker-compose / k8s)"]
    direction TB
    PAPI["portal-api :8080<br/>BFF + auth + audit"]
    MCPREG["mcp-registry :8081<br/>v0.1 read API"]
    SKILLREG["skills-registry :8082<br/>agentskills.io v1"]
    PG[("postgres<br/>catalog, audit, sessions")]
    MINIO[("MinIO<br/>skill tarballs")]
    PAPI --> PG
    PAPI --> MINIO
    MCPREG --> PG
    SKILLREG --> PG
    SKILLREG --> MINIO
  end

  WEB["portal-web :3000<br/>(Next.js, browser UI)"]
  PIPE["publish-pipeline<br/>(Argo: scan, sign, SBOM)"]
  FEISHU[(Feishu OAuth)]

  KAI -->|"search / publish / install token"| PAPI
  WEB --> PAPI
  WEB -->|"OAuth callback"| FEISHU
  PAPI -->|"verify token"| FEISHU
  PIPE -->|"publish signed artifact"| PAPI
```

**The flows split cleanly into two**: an MCP/Skill *publish* flow (one writer, many readers) and an *install* flow that every developer runs as often as they want.

### Publish flow

A package author runs `kai publish` once per release. The platform takes over from there — scanning, optionally signing, and gating on Feishu approval before the artifact is queryable.

```mermaid
sequenceDiagram
  autonumber
  actor Author
  participant kai as kai CLI
  participant api as portal-api
  participant pipe as publish-pipeline
  participant pg as postgres
  participant obj as MinIO
  participant feishu as Feishu Approval

  Author->>kai: kai publish mcp/team/foo@1.0.0 --manifest ...
  kai->>api: POST /api/v1/packages/.../versions
  api->>pg: insert version (status=pending)
  api->>obj: upload manifest / tarball
  api-->>kai: 202 Accepted (version id)
  api->>pipe: trigger Argo Workflow
  pipe->>pipe: scan, sign (cosign), SBOM (syft)
  pipe->>api: callback with attestations
  api->>feishu: open approval request
  feishu-->>api: approval signal
  api->>pg: status=published
  Note over api,pg: now queryable via search / install
```

### Install flow

The everyday loop. `kai install` resolves a package, asks portal-api for an install token, and projects each adapter's bytes into the IDE's documented config path. MCP entries are JSON/TOML edits with kai's `_managed_by` marker so user-authored entries are never overwritten; Skill bundles are file trees extracted under each client's native skills root.

```mermaid
sequenceDiagram
  autonumber
  actor Dev
  participant kai as kai CLI
  participant api as portal-api
  participant obj as MinIO
  participant fs as Local filesystem

  Dev->>kai: kai install skill/team/hello-world --scope project
  kai->>kai: resolve scope (cwd → git root or ~/)
  kai->>kai: preflight per adapter (e.g. Codex ≥ 0.23.0)
  kai->>kai: confirm write paths (project scope only)
  kai->>api: GET /api/v1/packages/.../versions/1.0.0
  api-->>kai: manifest + artifact_sha
  kai->>api: POST /api/v1/install-tokens
  api-->>kai: presigned URL
  kai->>obj: GET artifact (verify sha256)
  obj-->>kai: tarball
  kai->>fs: extract to <root>/&lt;ns&gt;-&lt;name&gt;/
  kai->>fs: drop .kai-managed.json marker
  Note over Dev,fs: Cursor / Claude / Codex pick it up<br/>on next launch (or hot-reload)
```

---

## Components

| Component | Folder | Purpose |
|---|---|---|
| `kai` CLI | [`cli/kai`](cli/kai) | Single-binary tool — login, search, publish, install, sync, doctor; writes Cursor / Claude Code / Codex config |
| `portal-api` | [`services/portal-api`](services/portal-api) | BFF: search, publish, OIDC/Feishu auth, install tokens, audit, teams |
| `mcp-registry` | [`services/mcp-registry`](services/mcp-registry) | Self-hosted [official MCP Registry v0.1](https://registry.modelcontextprotocol.io/) — IDEs can read it directly |
| `skills-registry` | [`services/skills-registry`](services/skills-registry) | [agentskills.io](https://agentskills.io/) v1-compatible Skill catalog |
| `portal-web` | [`services/portal-web`](services/portal-web) | Browser UI: catalog search, detail view, version history, Feishu sign-in |
| `publish-pipeline` | [`services/publish-pipeline`](services/publish-pipeline) | Argo Workflows: scan, sign, SBOM, gate |
| `go-common` | [`packages/go-common`](packages/go-common) | Shared Go: auth, errors, logging, objstore, version |

The live design canvas is at [`docs/architecture/mcp-skills-platform-architecture.canvas.tsx`](docs/architecture/mcp-skills-platform-architecture.canvas.tsx) (renders inside Cursor). All locked-in decisions live as ADRs under [`docs/adr/`](docs/adr/README.md).

---

## Install scopes

`kai install` writes to one of two scopes per invocation:

- **`--scope project`** (default) — writes to `<git-root>/...` so the install travels with the repo via git. Falls back to user scope automatically when cwd is not inside a repo. This is the team-sharing case: clone the repo, the MCPs and Skills are already there.
- **`--scope user`** — writes to `~/...` so the install is available across every project you open with that client. This is the personal-tooling case.

Each adapter writes the **vendor-documented native path** (no symlinks, no shared "neutral" directory) so `kai doctor` can speak truthfully about whether a given client will actually load each file. The full matrix:

| Client | MCP user | MCP project | Skill user | Skill project |
|---|---|---|---|---|
| Claude Code | `~/.claude.json` `mcpServers.<name>` | `<repo>/.mcp.json` `mcpServers.<name>` | `~/.claude/skills/<ns>-<name>/` | `<repo>/.claude/skills/<ns>-<name>/` |
| Cursor | `~/.cursor/mcp.json` `mcpServers.<name>` | `<repo>/.cursor/mcp.json` | `~/.cursor/skills/<ns>-<name>/` | `<repo>/.cursor/skills/<ns>-<name>/` |
| Codex CLI | `~/.codex/config.toml` `[mcp_servers.<name>]` | `<repo>/.codex/config.toml` (requires Codex ≥ 0.23.0) | `~/.codex/skills/<ns>-<name>/` ⚠️ | `<repo>/.agents/skills/<ns>-<name>/` ⚠️ |

⚠️ Codex Skills are upstream-experimental — kai writes them at the documented path, but they only load when `codex features enable skills` is set. `kai doctor` reports the flag state.

See [ADR-0011](docs/adr/0011-kai-install-scopes.md) for the full rationale, the rejected alternatives (translator layer, vendor-neutral `.agents/skills/` for everyone, exposing Claude's local scope as a third kai scope), and the on-disk migration story.

---

## 5-minute quickstart (Feishu OAuth)

Production-shape verification: real OAuth, no `--dev-email` shortcut. For unattended CI use, see [Annex A: Dev mode](#annex-a-dev-mode).

```bash
# 1. Configure Feishu (one-time). The seeded local stack uses the credentials
#    in deploy/local/.env; copy from .env.example if it doesn't exist:
cp deploy/local/.env.example deploy/local/.env
# … then edit FEISHU_APP_ID / FEISHU_APP_SECRET to your tenant's app.

# 2. Bring up postgres + minio + portal-api + mcp-registry + skills-registry.
#    AUTH_MODE defaults to feishu; AUTH_MODE=dev overrides for CI.
docker compose -f deploy/local/docker-compose.yml up -d --build

# 3. Start portal-web on the host (no Dockerfile yet) — needed for the
#    OAuth redirect target at http://localhost:3000/cli/authorize.
(cd services/portal-web && npm install && \
  PORTAL_API_URL=http://localhost:8080 npm run dev) &

# 4. Build kai and pre-build the example MCP image (the seeded echo
#    manifest points at this exact tag).
go build -o bin/kai ./cli/kai/cmd/kai
docker build -t ai-tools-hub/mcp-echo:1.0.1 examples/mcp-echo

# 5. Log in via Feishu. The CLI prints a URL; open it in your browser,
#    sign in with Feishu, and click "Authorize". The CLI then polls
#    the device-code endpoint until your session token lands.
KAI_REGISTRY=http://localhost:8080 ./bin/kai login

# 6. Install the seeded demo MCP and Skill into your IDEs. `--scope project`
#    is the default; the demo dir is now a git repo, so kai writes to its
#    .mcp.json / .claude/skills/ / .cursor/* instead of your $HOME.
KAI=$PWD/bin/kai
mkdir -p /tmp/kai-demo && cd /tmp/kai-demo && git init -q
"$KAI" install mcp/team-pay/echo --scope project --yes
"$KAI" install skill/team-fe/hello-world --scope project --yes

# 7. Verify it actually works. Inside the demo repo, ask Claude Code:
claude --permission-mode bypassPermissions -p \
  'Call mcp__team-pay-echo__echo with "hello". Print only the returned value.'
# expect: hello
```

Full step-by-step including expected output for each command, troubleshooting, and 4 scope × 2 artifact = 8 verification cells lives in [`docs/runbook/manual-e2e-kai-install.md`](docs/runbook/manual-e2e-kai-install.md).

---

## Local development cookbook

### Prerequisites (one-time, macOS)

```bash
brew install go bazelisk colima docker docker-compose node
mkdir -p ~/.docker/cli-plugins
ln -sf /opt/homebrew/opt/docker-compose/lib/docker/cli-plugins/docker-compose \
  ~/.docker/cli-plugins/docker-compose
colima start --cpu 4 --memory 6 --disk 40
```

`bazelisk` reads `.bazelversion` and downloads Bazel 7.4.1 on first use.

### Stack lifecycle

```bash
COMPOSE="docker compose -f deploy/local/docker-compose.yml"

$COMPOSE up -d --build              # first run, or after editing service code
$COMPOSE up -d                      # restart without rebuild
$COMPOSE ps                         # health + ports
$COMPOSE logs -f portal-api         # tail one service
$COMPOSE down                       # stop containers, keep volumes
$COMPOSE down -v                    # full reset (drop DB + MinIO)
```

Postgres is **not** published to host port 5432 (avoids colliding with unrelated dev databases). For host-side psql:

```bash
$COMPOSE exec postgres psql -U postgres -d ai_tools_hub
```

### Build the CLI

```bash
go build -o bin/kai ./cli/kai/cmd/kai    # daily inner loop (recommended)
bazel build //cli/kai/cmd/kai            # hermetic, CI parity
```

### Auth

| Mode | When | How |
|---|---|---|
| Feishu (production-shape) | default; verifies the real sign-in path | `kai login` → browser → Authorize |
| Dev (CI / unattended) | no human to click Authorize | bring stack up with `AUTH_MODE=dev`; `kai login --dev-email you@org.internal --dev-name "You"` |

Switch identities by isolating `$HOME`:

```bash
HOME=/tmp/alice-home ./bin/kai login --dev-email alice@example.com --dev-name "Alice"
HOME=/tmp/bob-home   ./bin/kai login --dev-email bob@example.com   --dev-name "Bob"
```

### Publish

```bash
# MCP server (manifest-only, no archive — image must exist on the host daemon
# before any IDE tries to launch the server):
docker build -t ai-tools-hub/mcp-echo:1.0.1 examples/mcp-echo
./bin/kai publish mcp/team-pay/echo@1.0.1 \
  --manifest examples/mcp-echo/mcp.json \
  --visibility internal --team t_payments

# Skill from a directory (kai builds the tarball, hashes it, uploads to MinIO):
./bin/kai publish skill/team-fe/hello-world@1.0.0 \
  --from-dir examples/skill-hello-world \
  --visibility internal --team t_frontend
```

`--team` takes the team **id** (e.g. `t_payments`), not the slug. See `services/portal-api/internal/store/seed/seed.sql` for the seeded set. A non-existent id trips the `packages_owner_team_fkey` FK with a 500.

Versions must be **SemVer 2.0.0**: `MAJOR.MINOR.PATCH`, no leading zeros, optionally with a pre-release suffix (`-rc.1`). The `v` prefix and `+build` metadata are rejected. Enforced both client-side and by the `versions_semver_format` DB check.

| Accepted | Rejected |
|---|---|
| `1.0.0`, `0.10.2`, `1.2.3-rc.1`, `2025.3.27` (CalVer) | `v1.0.0`, `latest`, `1.0`, `2025.03.27`, `2.0.0+sha.abcd` |

### Install, subscribe, sync

```bash
./bin/kai search                                # list catalog
./bin/kai search echo                           # filter by keyword

# install — scope is mandatory semantically (defaults to project)
./bin/kai install   mcp/team-pay/echo --scope project --yes
./bin/kai install   mcp/team-pay/echo --scope user --ide cursor --yes
./bin/kai uninstall mcp/team-pay/echo --scope project --yes

# subscriptions — server-side desired-state
./bin/kai subscribe   mcp/team-pay/echo --ide cursor
./bin/kai subscribe   skill/team-fe/hello-world --ide any
./bin/kai subscriptions
./bin/kai sync --scope project --yes            # reconcile IDE configs to subs
./bin/kai unsubscribe skill/team-fe/hello-world --ide any
```

`--yes` skips the "kai will write the following:" confirmation in project scope; it's required when stdin is not a terminal (CI). `--force` overrides recoverable preflight failures (currently only Codex < 0.23.0 CVE warning).

### Diagnose

```bash
./bin/kai doctor                                # full report

# expect, abbreviated:
#   Registry:
#     identity: lei.qian@ksher.com (expires ...)
#     healthz:  ok
#   IDEs:
#     cursor:
#       [user]    mcp config: ~/.cursor/mcp.json     managed: [...]
#       [project] mcp config: <repo>/.cursor/mcp.json managed: [...]
#     claude:
#       [user]    mcp config: ~/.claude.json         managed: [...]
#       [project] mcp config: <repo>/.mcp.json       managed: [...]
#     codex:
#       skills flag: enabled (default ...)
#       [user]    mcp config: ~/.codex/config.toml
#       [project] mcp config: <repo>/.codex/config.toml
#   Skill drift:
#     [user]:    ok (no drift)
#     [project]: ok (no drift)

curl -s localhost:8080/healthz                  # portal-api
curl -s localhost:8081/healthz                  # mcp-registry
curl -s localhost:8082/healthz                  # skills-registry
```

The **skill drift** rows compare the `artifact_sha` of each kai-managed skill across every IDE root at a given scope. A `DRIFT across N copies` row means one of the file trees was hand-edited or partially installed; the fix command is printed inline.

### Probe the registries directly

```bash
# MCP Registry v0.1
curl -s localhost:8081/v0/servers | jq
curl -s localhost:8081/v0/servers/team-pay/echo/versions | jq

# Skills Registry (agentskills.io v1)
curl -s localhost:8082/skills/v1/skills | jq
curl -s localhost:8082/skills/v1/skills/team-fe/hello-world | jq
curl -sI localhost:8082/skills/v1/skills/team-fe/hello-world/1.0.0/archive  # 302 → MinIO
```

### Reset to a clean slate

```bash
$COMPOSE down -v                                # drop DB + object store
rm -rf bin/kai ~/.config/kai                    # forget local CLI state
$COMPOSE up -d --build
```

---

## Build systems

Two parallel build paths — both supported, both checked in CI:

| Path | Used for | Strengths |
|---|---|---|
| `go build` via `go.work` | Daily inner loop, e2e scripts | <1s incremental, no extra tooling |
| `bazel build //...` | CI authoritative build, future SBOM/cosign | Hermetic, reproducible, single graph across services + CLI |

The Bazel side uses `rules_go` + `gazelle` (Bzlmod). A synthetic aggregator at [`tools/bazel-deps/`](tools/bazel-deps/) pins every direct dep to one version that gazelle ingests; [`tools/check-bazel-deps.sh`](tools/check-bazel-deps.sh) (run in CI) enforces the aggregator stays in lockstep with each service's `go.mod`. See [ADR-0002](docs/adr/0002-monorepo-with-bazel.md) for context.

`portal-web` and OCI image targets are intentionally **not** in Bazel today — they'll move under `aspect_rules_ts` and `rules_oci` in a later milestone.

<details>
<summary>Bazel cheat-sheet (click to expand)</summary>

### Building

```bash
bazel build //...                                    # everything
bazel build //cli/kai/cmd/kai:kai                    # kai CLI
bazel build //services/portal-api/cmd/portal-api     # portal-api
bazel build //cli/kai/...                            # all kai sub-packages
```

### Testing

```bash
bazel test //...                       # all tests (exit 4 = no tests is OK)
bazel test //cli/kai/...
```

`test --test_output=errors` is set in `.bazelrc` — failures print full output.

### Gazelle (BUILD file generation)

```bash
bazel run //:gazelle                   # sync all BUILD.bazel from Go imports
git diff -- '*.bazel'                  # verify nothing unexpected
```

### Lint & format

```bash
bazel run //:lint                      # all linters
bazel run //:lint -- --fail-fast       # stop on first failure (CI)

bazel run //tools/lint:go              # Go (all modules via go.work)
bazel run //tools/lint:sh              # shell scripts
bazel run //tools/lint:web             # TS / JSON

tools/format.sh                        # auto-format in place
tools/format.sh --check                # CI-style check
```

| Tool | Version | Scope | Hermetic? |
|---|---|---|---|
| buildifier | 7.3.1 | BUILD / .bzl | Yes |
| shellcheck | 0.10.0 | `*.sh` | Yes |
| golangci-lint | 2.5.0 | Go | Yes |
| biome | 1.9.4 | TS / JSON | npm (hermetic in a later milestone) |

Biome requires `cd services/portal-web && npm install` before first use.

### Dependency hygiene

```bash
bash tools/check-bazel-deps.sh                 # verify aggregator in sync

# After adding/updating a Go dep in a service:
cd tools/bazel-deps && GOWORK=off go mod tidy
cd ../..
bazel mod tidy                                 # sync MODULE.bazel use_repo()
bazel run //:gazelle                           # regenerate BUILD files
```

Aggregator (`tools/bazel-deps/go.mod`) exists because gazelle 0.50 only supports one `go_deps.from_file` — all third-party Go deps live in a single `go.mod`.

### Troubleshooting

```bash
bazel clean                            # remove build outputs
bazel clean --expunge                  # full reset (re-downloads everything)
bazel info workspace                   # print workspace root
bazel query "kind(go_binary, //...)"   # list all Go binaries
bazel query "deps(//cli/kai/cmd/kai)"  # show kai's dependency graph
```

</details>

---

## Annex A: Dev mode

For CI runs or smoke tests where no human can click Authorize:

```bash
AUTH_MODE=dev docker compose -f deploy/local/docker-compose.yml up -d --build

./bin/kai login --dev-email alice@example.com --dev-name "Alice"
# everything else works identically — the device-code verification URI
# degrades to /auth/device/dev on portal-api, no portal-web required.
```

Do **not** ship dev-mode credentials to anything user-facing — the server trusts the email field as-is.

---

## Where to learn more

- **All architecture decisions**: [`docs/adr/README.md`](docs/adr/README.md) — every locked-in trade-off is one of the 12 ADRs there. ADR-0011 covers `kai install` scopes; ADR-0006 covers cross-IDE rule generation; ADR-0009 covers signing.
- **Manual end-to-end runbook**: [`docs/runbook/manual-e2e-kai-install.md`](docs/runbook/manual-e2e-kai-install.md) — copy-pasteable commands with expected output for all 8 verification cells (Cursor/Claude × user/project × MCP/Skill).
- **Contribution flow**: [`CONTRIBUTING.md`](CONTRIBUTING.md).
- **Live design canvas** (renders in Cursor): [`docs/architecture/mcp-skills-platform-architecture.canvas.tsx`](docs/architecture/mcp-skills-platform-architecture.canvas.tsx).

## License

Apache-2.0 — see [LICENSE](LICENSE).
