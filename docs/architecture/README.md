# Architecture

This directory holds the **single source of truth** for the platform's architecture.

## Files

| File | Purpose |
|---|---|
| [`mcp-skills-platform-architecture.canvas.tsx`](mcp-skills-platform-architecture.canvas.tsx) | Live, interactive architecture document — system diagram, data model, API list, CLI design, deployment topology, security checklist, roadmap, risks. |
| _(future)_ `data-model.md` | Detailed Postgres schemas with constraints/indexes (lands in M1) |
| _(future)_ `sequence-diagrams/*.md` | Sequence diagrams for publish, install, sync, OIDC login |
| _(future)_ `adr-summary.md` | Auto-generated index of accepted ADRs |

## How to read the canvas

The `.canvas.tsx` file is **valid TypeScript/React** — you can read the source directly to understand the architecture.

For the full interactive view, open it as a Cursor Canvas:

### One-time setup (when you first open this repo in Cursor)

1. Open `ai-tools-hub` as a workspace in Cursor.
2. Cursor allocates a workspace directory at `~/.cursor/projects/<workspace-id>/`. Find your `<workspace-id>`:
   ```bash
   ls -lt ~/.cursor/projects/ | head -5
   # The most recently modified one matching your workspace path is usually it.
   ```
3. Copy the canvas file into the workspace's `canvases/` directory:
   ```bash
   WS_ID="$(ls -t ~/.cursor/projects/ | grep -i ai-tools-hub | head -1)"
   mkdir -p "~/.cursor/projects/$WS_ID/canvases"
   cp docs/architecture/mcp-skills-platform-architecture.canvas.tsx \
      "~/.cursor/projects/$WS_ID/canvases/"
   ```
4. In Cursor's chat, ask the agent to "open the architecture canvas" — or click the file path in any agent response that references it.

### Why isn't it auto-detected?

Cursor's canvas runtime only renders `.canvas.tsx` files placed under `~/.cursor/projects/<workspace>/canvases/`. We keep the source-of-truth here in `docs/architecture/` because:

- It must live with the code in version control.
- It must be reviewable in PRs.
- It must survive Cursor workspace re-creation.

The `cp` step above is a one-liner per workstation. Once we have time, [tools/](../../tools/) will gain an `install-canvas.sh` helper.

## Updating the architecture

When you change architecture:

1. Open your **local** copy of the canvas in Cursor (the one under `~/.cursor/projects/.../canvases/`).
2. Edit it visually or by editing the source.
3. Copy the updated file back into this directory: `cp ~/.cursor/projects/$WS_ID/canvases/mcp-skills-platform-architecture.canvas.tsx docs/architecture/`.
4. **Open an ADR** in [../adr/](../adr/) describing the change, its rationale, and consequences.
5. Submit a PR. Both the canvas diff and the ADR must be reviewed by `@org/ai-platform` and `@org/staff-engineers` (see [CODEOWNERS](../../CODEOWNERS)).

## Canvas content map

The canvas is divided into 11 numbered sections — keep this map in sync when sections change:

| § | Section | What it contains |
|---|---|---|
| 1 | System architecture | Four-layer SVG diagram (clients / gateway / services / storage) |
| 2 | Service inventory | Table of services, tech stack, storage, reuse |
| 3 | Core data model | `package` / `version` / `team` / `approval` / `audit` |
| 4 | API design | MCP Registry v0.1 endpoints + Portal API + Skills Registry |
| 5 | CLI design | `kai` commands + adapter pattern |
| 6 | IDE adapter matrix | Cursor / Codex / Claude Code / Copilot |
| 7 | Publish pipeline | Six-step SVG flow |
| 8 | Deployment topology | Two K8s namespaces with pods |
| 9 | Security checklist | Identity, integrity, runtime, audit |
| 10 | Roadmap | M0 → M4+ |
| 11 | Risks & mitigations | Table |
