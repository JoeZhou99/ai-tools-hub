# ADR-0001: Record architecture decisions

- **Status**: Accepted
- **Date**: 2026-04-27
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform, @staff-engineers

## Context

`ai-tools-hub` will involve dozens of cross-cutting decisions across multiple languages, services, and IDEs. Without a written trail:

- Newcomers re-litigate decisions that were already made (and rejected).
- Old decisions appear arbitrary because their context is lost.
- Architectural drift goes unnoticed until it hurts.

Slack, wiki pages, and issue threads have all proven insufficient at the scale we expect (50–500 R&D users in year one).

## Decision

We will record every significant architecture decision in [docs/adr/](.) using the [Michael Nygard ADR](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions) format, one decision per Markdown file, numbered monotonically starting at `0001`.

A decision is "significant" if it satisfies any of these:

1. Adds, removes, or replaces a service or major component.
2. Changes a public API contract (REST, gRPC, CLI flag).
3. Changes the build system, deployment topology, or storage backend.
4. Introduces a new programming language to the repo.
5. Changes auth, signing, or audit semantics.

ADRs ship as part of the PR that introduces the change. They cannot be edited after merge — superseding ADRs are written instead.

## Alternatives considered

### Alternative A: Confluence wiki / Notion

- Pros: rich text, easier for non-engineers to edit.
- Cons: not version-controlled with code; no review workflow; goes stale; access controls bifurcate from the repo.
- Why rejected: decisions and code drift apart.

### Alternative B: Long-form design docs in a `/docs` folder, no template

- Pros: maximum freedom of expression.
- Cons: variable quality, hard to scan, no agreed-on minimum (context / decision / consequences). Reviewers can't tell at a glance whether the doc is sufficient.
- Why rejected: ADR template is lightweight and produces consistent artifacts.

### Alternative C: Inline comments in code

- Pros: closest possible to the implementation.
- Cons: no place for cross-cutting decisions ("we picked Bazel"); no rejection rationale.
- Why rejected: complementary, not a replacement.

## Consequences

- **Positive**: durable institutional memory; PR reviewers explicitly approve the rationale; new joiners can read the ADR index to understand "why we are where we are".
- **Negative / risk**: small per-PR overhead (~30 minutes for the proposing engineer). Mitigated by the simple template and clear "is this significant?" checklist.
- **Follow-ups**: ensure CI lints that any PR touching `services/`, `cli/`, or `MODULE.bazel` has a corresponding `docs/adr/` change OR an explicit `[no-adr]` tag in the PR description.

## References

- [Documenting Architecture Decisions — Michael Nygard, 2011](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions)
- [adr.github.io](https://adr.github.io/)
- [docs/adr/0000-template.md](0000-template.md)
