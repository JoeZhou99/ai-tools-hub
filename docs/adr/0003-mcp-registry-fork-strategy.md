# ADR-0003: Fork the official MCP Registry rather than re-implement

- **Status**: Accepted
- **Date**: 2026-04-27
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform-backend, @security

## Context

The MCP ecosystem standardized on the [Registry v0.1 specification](https://modelcontextprotocol.io/registry/about) in late 2025. Every major IDE — Cursor, VS Code/Copilot, Claude Code, the recent Codex CLI extension — can consume v0.1-compliant registries either natively or via configuration.

We need a registry implementation that:

1. Implements v0.1 spec exactly (`GET /v0.1/servers`, version endpoints, CORS).
2. Supports private servers, OIDC auth on submit/admin paths, and audit hooks.
3. Stays in sync with the spec as it evolves to v1.0 and beyond.

## Decision

We will **fork the official open-source MCP Registry** ([modelcontextprotocol/registry](https://github.com/modelcontextprotocol/registry)) into [`services/mcp-registry/`](../../services/mcp-registry) using **`git subtree`** (not submodule). On top of the upstream code, we apply a small set of internal patches:

1. OIDC middleware on write endpoints (publish / yank / admin).
2. Audit log emission to our central log pipeline.
3. CORS allowlist sourced from config (rather than `*`) for IDE clients only.
4. Storage adapter for our internal Postgres + MinIO instead of upstream's defaults.

We track upstream and rebase our patches periodically via `git subtree pull`.

The build target lives at `//services/mcp-registry:registry` and is compiled by `rules_go`.

## Alternatives considered

### Alternative A: Re-implement v0.1 spec from scratch

- Pros: Full control; no upstream baggage; we can pick our own framework.
- Cons: Spec is ~30 endpoints with subtle CORS / pagination / version semantics. Re-implementing means re-discovering bugs upstream has already fixed. We'd lag spec updates by weeks/months.
- Why rejected: We get no leverage from re-implementation; "buy" beats "build" here.

### Alternative B: Use Azure API Center (managed)

- Pros: Zero ops; built-in governance; first-class Microsoft support.
- Cons: Requires Azure tenancy; vendor lock-in; opaque to internal audit; data leaves our perimeter.
- Why rejected: Internal-only, security review preferred self-hosted.

### Alternative C: TrueFoundry / commercial registry

- Pros: Polished UX out of the box.
- Cons: Per-seat licensing at our scale (200+ users) is expensive; less control over patches.
- Why rejected: Cost & control. We may revisit if we hit operational scaling limits.

### Alternative D: Git submodule of upstream

- Pros: Clean separation; easy to verify the upstream commit pointer.
- Cons: Contributors must `git submodule init` & `update`; CI complexity; cannot apply local patches without forking the submodule itself.
- Why rejected: Subtree gives us editable patches in our main tree with simpler ergonomics.

## Consequences

- **Positive**:
  - Day-one v0.1 compliance with all major IDEs.
  - Patches live in our tree, reviewable in PRs.
  - Periodic `subtree pull` keeps us current.
- **Negative / risk**:
  - Merge conflicts on `subtree pull` when our patches and upstream changes touch the same files. Mitigated by keeping our patch surface minimal and well-contained (middleware files, not core logic).
  - We inherit upstream's security posture. Mitigated by mirroring upstream advisories into our security review process.
- **Follow-ups**:
  - M1 task: perform initial `git subtree add --prefix=services/mcp-registry https://github.com/modelcontextprotocol/registry main --squash`.
  - M1 task: write our 4 internal patches as separate commits / well-documented diffs.
  - Pre-GA: subscribe `@org/security` to upstream releases for vuln advisories.
  - Document the `subtree pull` cadence (we propose monthly) in the ops runbook.

## References

- [Canvas §1 (System architecture) and §2 (Service inventory)](../architecture/mcp-skills-platform-architecture.canvas.tsx)
- [Official MCP Registry repo](https://github.com/modelcontextprotocol/registry)
- [Registry v0.1 spec](https://modelcontextprotocol.io/registry/about)
- [git-subtree man page](https://git-scm.com/docs/git-subtree)
