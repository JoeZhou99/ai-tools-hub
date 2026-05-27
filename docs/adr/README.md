# Architecture Decision Records

This directory tracks every significant architecture decision in `ai-tools-hub`, following the [Michael Nygard ADR style](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions).

## Why ADRs?

A short, dated record of *why* we chose one path over the alternatives.

ADRs answer questions like "Why Bazel and not Turborepo?", "Why Go and not Python for the CLI?", "Why fork the official MCP Registry instead of building our own?" — questions whose answers tend to evaporate from people's memory within months.

See [ADR-0001](0001-record-architecture-decisions.md) for the meta-decision to use ADRs.

## Index

| # | Title | Status |
|---|---|---|
| [0001](0001-record-architecture-decisions.md) | Record architecture decisions | Accepted |
| [0002](0002-monorepo-with-bazel.md) | Monorepo with Bazel + Bzlmod | Accepted |
| [0003](0003-mcp-registry-fork-strategy.md) | Fork the official MCP Registry rather than re-implement | Accepted |
| [0004](0004-cli-language-go.md) | `kai` CLI in Go | Accepted |
| [0005](0005-project-ai-host.md) | Project AI host — committable `.kai/` directory | Proposed |
| [0006](0006-cross-ide-rule-generation.md) | Cross-IDE rule generation from a single source | Proposed |
| [0007](0007-memory-layer.md) | Memory layer — project-scoped and machine-scoped agent memory | Proposed |
| [0008](0008-role-based-bundles.md) | Role-based bundles as a new package kind | Proposed |
| [0009](0009-publish-pipeline-signing.md) | Publish pipeline — Sigstore signing, syft SBOMs, Argo gating | Proposed |
| [0010](0010-mcp-sandbox-runtime.md) | MCP sandbox runtime | Proposed |
| [0011](0011-kai-install-scopes.md) | `kai install` scopes for MCP servers and Agent Skills | Proposed |

## Authoring a new ADR

1. Copy [0000-template.md](0000-template.md) to `NNNN-kebab-case-title.md`, where `NNNN` is the next free integer.
2. Fill in **Status**, **Context**, **Decision**, **Consequences**, and **Alternatives considered**.
3. Open a PR. ADRs require review by `@org/ai-platform` AND `@org/staff-engineers`.
4. After merge, add the row to the index above in the same PR (or a follow-up).

## Status lifecycle

```
Proposed → Accepted → Deprecated → Superseded(by NNNN)
                       ↓
                    Rejected (only from Proposed)
```

- **Proposed** — under discussion in PR
- **Accepted** — merged; the decision is in effect
- **Superseded** — replaced by a later ADR; never delete the old file
- **Deprecated** — no longer recommended but no replacement exists yet

Never edit the body of an Accepted ADR. If circumstances change, write a new one that supersedes it.
