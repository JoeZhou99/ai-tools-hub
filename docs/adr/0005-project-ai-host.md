# ADR-0005: Project AI host — committable `.kai/` directory

- **Status**: Proposed
- **Date**: 2026-05-11
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform, @staff-engineers, @devx

## Context

`kai` today writes IDE-specific config (`.cursor/mcp.json`, `.codex/config.toml`, `.claude/settings.json`) directly under the user's home directory or sprinkled across a repo's IDE-specific dotfiles. This works for "install a tool on my laptop", but breaks down once we want any of:

1. **Project-level reproducibility** — a teammate cloning the repo gets the same set of MCPs and Skills the project author depends on, without manually re-installing.
2. **Code review of AI tooling changes** — adding an MCP server with filesystem write access today is invisible to reviewers; it should be a diff in the repo.
3. **Foundation for ADR-0006 (rule generation) and ADR-0007 (memory)** — both need a project-scoped, in-repo home that all IDEs read from.
4. **CI integration** — a future linter ("does this repo's pinned MCP set still resolve?") needs a single file to read.

We need a directory at the repo root that is the single source of truth for the project's AI tooling state, committed to git, reviewed in PRs, and authoritative over per-user defaults.

Design constraints:

- Must work in repos that already have a `.cursor/`, `.claude/`, or `.codex/` directory — we don't move existing files.
- Must be opt-in per repo. A repo without `.kai/` continues to work as it does today (kai falls back to per-user installs).
- Must not couple to any specific IDE's directory layout — the IDE-specific files remain owned by their respective IDEs.
- Must be diffable — JSON or YAML, not a binary store.

## Decision

We will introduce a project-level **`.kai/`** directory at the repo root. It is the single, committable source of truth for the project's AI tooling state. `kai` reads it on every command and treats it as authoritative over global config.

### Directory layout (v1)

```
.kai/
├── host.config.json    # required — project metadata, schema version, IDE targets
├── packages.lock.json  # generated — exact MCP/Skill versions, like package-lock.json
├── rules.yaml          # optional — ADR-0006 source for cross-IDE rule generation
├── memory/             # optional — ADR-0007 project-scoped agent memory
└── skills/             # optional — locally-vendored skill bundles (vs. registry-fetched)
```

### `host.config.json` schema (v1)

```jsonc
{
  "$schema": "https://aihub.internal/schemas/host.config.v1.json",
  "schemaVersion": 1,
  "project": { "name": "rate-api", "team": "payments" },
  "ides": ["cursor", "codex", "claude", "windsurf"],   // which IDEs this project targets
  "packages": {
    "mcp": [
      { "ref": "mcp/platform/postgres", "version": "^1.2.0" },
      { "ref": "mcp/platform/filesystem", "version": "1.0.4" }
    ],
    "skill": [
      { "ref": "skill/payments/test-harness", "version": "^0.3.0" }
    ]
  },
  "rules": { "source": ".kai/rules.yaml" },              // ADR-0006
  "memory": { "enabled": true, "path": ".kai/memory" }   // ADR-0007
}
```

### CLI surface

- `kai host init` — scaffold `.kai/host.config.json` from a guided prompt or `--template <role>`.
- `kai host install` — read `host.config.json`, resolve and install every package for every targeted IDE. Generates `packages.lock.json`. Run on `git pull` analogous to `npm ci`.
- `kai host doctor` — validate `host.config.json` against the schema, check for drift between the lock file and what's actually installed, report missing IDEs.
- All existing commands (`kai install`, `kai subscribe`) gain a `--project` flag (default: auto-detect by walking up for `.kai/`). When in a project, `kai install foo` adds the package to `host.config.json` AND installs it, mirroring `npm install foo` semantics.

### Authority order

1. CLI flag (`--ide cursor`) — overrides everything.
2. `.kai/host.config.json` — project authority.
3. `~/.config/kai/config.toml` — user defaults.
4. Hard-coded fallbacks.

Where two contexts overlap (e.g., user has both project and personal subscriptions), the project version wins for that repo's IDE config; personal subscriptions remain for files outside the repo.

### Backward compatibility

A repo without `.kai/` is unchanged. `kai install foo` outside a project continues to write to the user's home directory exactly as it does today. The first `kai host init` in an existing repo is non-destructive — it does not move existing `.cursor/` or `.claude/` files.

## Alternatives considered

### Alternative A: Re-use an existing dotfile (`.aitools`, `package.json` field, `pyproject.toml` block)

- Pros: zero new top-level directory; piggybacks on familiar files.
- Cons: forces a host language (`package.json` implies Node; `pyproject.toml` implies Python). The repo we're configuring may be Go, Rust, or polyglot. Also: extension points in those files are typically owned by their respective tools, and squatting an `aiTools` field invites collisions.
- Why rejected: tool-language coupling we don't want.

### Alternative B: Re-use one IDE's existing directory (`.cursor/` or `.claude/`) as the project source

- Pros: no new directory; IDE already reads it.
- Cons: locks us to that IDE's schema, which is owned upstream and changes without our input. Other IDEs would have to read a foreign IDE's config — confusing semantics, brittle to upstream rename.
- Why rejected: we'd become a hostage to whichever IDE we picked.

### Alternative C: Server-side project records (no in-repo file)

- Pros: nothing to commit; central source of truth in portal-api.
- Cons: tooling state is not visible in the diff that introduced it. Reviewers can't see "this PR adds an MCP server with shell access". Offline / air-gapped clones don't work. Disaster recovery requires DB restore even for tooling state.
- Why rejected: tooling state should live next to the code it affects.

### Alternative D: `.aihub/` instead of `.kai/`

- Pros: matches the product name; less coupling to the CLI binary name.
- Cons: a future rename of either the product or the CLI would create churn; `.kai/` is shorter and matches the binary the user types most often. The product brand can change while keeping the CLI verb stable (same as `npm` outliving "Node Package Manager" branding).
- Why rejected: ergonomic. We accept the small risk of CLI rename later.

## Consequences

- **Positive**:
  - Reviewers see a diff when a project's MCP set changes.
  - `git clone && kai host install` is a deterministic onboarding for any repo.
  - Provides the foundation block ADR-0006 (rules) and ADR-0007 (memory) build on.
  - Lock file enables a `kai host audit` CI gate later (e.g., "this repo pins an MCP with a known CVE").
- **Negative / risk**:
  - **Two sources of truth during transition** — repos may have both `.cursor/mcp.json` (hand-edited) and `.kai/host.config.json`. `kai host doctor` must surface this clearly. We accept the drift window in exchange for not force-migrating.
  - **Schema versioning** — once we ship `schemaVersion: 1`, every breaking change requires a `2` and a migration. Mitigated by keeping v1 minimal and additive-friendly.
  - **Discoverability** — users may not realize `kai install` behaves differently inside a project. The CLI should print a one-line banner ("operating in project mode: rate-api") whenever it detects a `.kai/`.
- **Follow-ups required**:
  - JSON Schema published at `https://aihub.internal/schemas/host.config.v1.json` and vendored at `services/portal-api/internal/schema/host.config.v1.json`.
  - `kai host init/install/doctor` implementation (`cli/kai/internal/cli/host.go`).
  - Gitignore guidance for `.kai/memory/` machine-private subpaths (covered fully in ADR-0007).
  - Portal-web: detail page should display "Used by N projects" pulled from `host.config.json` indexing once a cron scrapes our internal source-mirror.

## References

- [ADR-0006](0006-cross-ide-rule-generation.md) — rule generation reads `.kai/rules.yaml`.
- [ADR-0007](0007-memory-layer.md) — memory lives under `.kai/memory/`.
- [ADR-0008](0008-role-based-bundles.md) — `kai host init --template data-science` installs a bundle into a fresh `.kai/`.
- Inspiration: `package.json` + `package-lock.json` separation; `pyproject.toml` + `poetry.lock`.
