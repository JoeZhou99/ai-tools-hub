# ADR-0007: Memory layer — project-scoped and machine-scoped agent memory

- **Status**: Proposed
- **Date**: 2026-05-11
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform, @security, @staff-engineers
- **Depends on**: [ADR-0005](0005-project-ai-host.md)

## Context

Agents lose context between sessions. Today every IDE solves this differently — Cursor has `.cursor/rules`, Claude has its own session memory, Codex has nothing durable. None of them solve the actual user problem, which has two distinct shapes:

1. **Shared project knowledge.** "We use Drizzle, not Prisma. The `vendor/` directory is checked-in dependencies — never modify it. The seed user is `alice@example.com`." This is the same for every engineer on the team and **should be in git**.
2. **Private working notes.** "I'm currently debugging the publish-pipeline retry logic — when I come back tomorrow, the suspect file is `worker.go:142`." This belongs to one person on one machine and **must not be in git** (clutter, occasional secrets, irrelevant to teammates).

Naively conflating these gives you either a useless wiki (too generic) or a privacy hazard (someone's debug notes leak into the PR). The two scopes need separate physical storage with the same logical retrieval surface.

`.kai/` (ADR-0005) gives us a place to put the project scope. The machine scope needs a home outside any repo. The CLI must address both transparently so an agent doesn't need to know which is which when reading; the agent only cares when writing.

## Decision

We will ship two storage scopes with a single read surface and explicit write surfaces.

### Storage layout

```
<repo-root>/
  .kai/
    memory/                       # PROJECT scope — committed to git
      project.md                  # the curated, reviewed knowledge base
      decisions/                  # one .md per non-ADR decision worth remembering
      glossary.md
      .gitignore                  # contains: nothing yet — present to assert intent

~/.kai/memory/
  global.md                       # MACHINE scope — never enters git
  projects/
    <project-id>/                 # keyed by the project field in host.config.json
      scratch.md                  # personal notes for this project
      sessions/                   # per-session journals, auto-rotated after 30 days
```

Project ID is the `project.name` from `.kai/host.config.json` (ADR-0005) namespaced by the user's normalized git remote origin to avoid collision between two repos that happen to share a project name.

### CLI surface

- `kai memory init` — scaffold `.kai/memory/project.md` and machine-scope counterpart on first use.
- `kai memory doctor` — sanity-check both scopes; warn if `.kai/memory/` contains files that look like personal notes (heuristic: includes today's date, lowercase TODOs, the user's username).
- `kai memory grep <query>` — full-text search across both scopes; results clearly tagged `[project]` or `[machine]`.
- `kai memory write --scope project|machine <path>` — explicit, scope-required writer. We refuse to default this flag, by design.

### Agent retrieval

Agents read both scopes by calling an MCP server we provide (`mcp/platform/memory`). Returns Markdown chunks tagged with their scope. Project scope is presented first when the agent ranks context; machine scope is fallback. The MCP server lives in this repo at `services/mcp-memory/`.

### Write discipline

Writes from agents go to **machine scope by default**. Promoting from machine to project is a deliberate human action — either:

- `kai memory promote <file>` — moves the file, opens an editor for review, then stages it for git.
- The user manually edits `.kai/memory/project.md`.

We do not give the agent direct write access to project scope. This is the core privacy / quality boundary; treat it like the line between `git add` and `git push`.

### Sync model

- **Project scope**: ordinary git. No extra sync layer. Conflicts resolved by `git merge`.
- **Machine scope**: local-only by default. A future opt-in could sync `~/.kai/memory/` to a personal cloud bucket via the user's own credentials; we explicitly defer that to a separate ADR if anyone asks for it.

### Gitignore guidance

`.kai/memory/.gitignore` is empty by design — its presence asserts "yes, everything in this directory is intentionally tracked". The repo's top-level `.gitignore` gains:

```
# Machine-scoped agent memory lives in ~/.kai/memory; nothing under .kai/ should be ignored.
```

## Alternatives considered

### Alternative A: Single scope, all in `.kai/memory/` with `.gitignore` patterns

- Pros: one directory; familiar pattern from `node_modules`.
- Cons: every user invents their own gitignore rules; private notes leak into PRs the moment someone forgets. Failure mode is silent and undoable (history retains the leak).
- Why rejected: privacy must be the default, not opt-out.

### Alternative B: Single scope, all under `~/.kai/memory/`, nothing in repo

- Pros: zero git footprint.
- Cons: project knowledge cannot be shared. Every engineer rediscovers the same conventions. Onboarding regresses to "ask the senior on Slack".
- Why rejected: misses half the use case.

### Alternative C: Push everything to portal-api as a server-side memory store

- Pros: searchable across all projects; one canonical surface.
- Cons: requires network for every memory read (latency in the agent's hot path). Backups become a hosted-service obligation. Compliance scope balloons — we'd be storing the user's working notes, not just package metadata.
- Why rejected: latency, compliance, ownership all argue against centralization.

### Alternative D: Reuse each IDE's own memory feature (Cursor rules, Claude session memory)

- Pros: zero new tooling.
- Cons: every IDE's mechanism is different and lossy across sessions. None of them cleanly separate project vs. personal. Locks the user into one IDE.
- Why rejected: the problem we're solving exists *because* IDE-native memory is fragmented.

### Alternative E: Use the existing `~/.claude/memory/` (from Claude Code) as the machine-scope home

- Pros: existing precedent; some users already populate it.
- Cons: couples our memory layer to one IDE's directory layout. If Claude Code renames or restructures it, we break.
- Why rejected: IDE-agnostic CLI mustn't reach inside an IDE's home directory.

## Consequences

- **Positive**:
  - Privacy default is correct: agent writes go to machine scope; promotion is explicit.
  - Project scope behaves like documentation — diff, review, history.
  - One read surface (`mcp/platform/memory`) regardless of which IDE invokes it.
  - Composable with ADR-0006 rules: rules are imperative ("how to behave"), memory is informational ("what's true").
- **Negative / risk**:
  - **Two scopes is a concept users must learn.** Mitigated by: `kai memory doctor` proactively explaining when it detects misplaced content; clear error messages on `kai memory write` without `--scope`.
  - **The `mcp/platform/memory` server becomes a hot dependency** — if it crashes, agents lose memory context. Mitigated by keeping it stateless over the filesystem, so restart is instant.
  - **Repo-level memory can grow unbounded.** Mitigated by `kai memory doctor` warning at >2 MB and `kai memory archive` to roll old decisions into a dated archive file.
- **Follow-ups required**:
  - `cli/kai/internal/memory/` — scope resolution, project-id derivation, write/promote/grep/doctor.
  - `services/mcp-memory/` — the MCP server itself; sandboxable (ADR-0010) since its filesystem footprint is well-defined.
  - Portal-web: a "Memory" tab on the project detail page that previews `.kai/memory/project.md` rendered.
  - Document promotion etiquette in `docs/memory.md`: what belongs in project scope, what doesn't.

## References

- [ADR-0005](0005-project-ai-host.md) — provides `.kai/`.
- [ADR-0010](0010-mcp-sandbox-runtime.md) — `mcp/platform/memory` will be one of the first servers run sandboxed.
- Prior art: Claude Code's session memory; Cursor's rules; the general direction of CRDT-backed shared notes (we are deliberately not adopting CRDTs — git is sufficient for the project scope).
