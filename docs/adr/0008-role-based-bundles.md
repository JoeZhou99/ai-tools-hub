# ADR-0008: Role-based bundles as a new package kind

- **Status**: Proposed
- **Date**: 2026-05-11
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform-backend, @devx, @staff-engineers
- **Depends on**: [ADR-0005](0005-project-ai-host.md)

## Context

Onboarding a new engineer onto an AI stack today is a checklist: install five MCP servers, fetch three Skills, drop a `rules.yaml` template into `.kai/`. Each role (data scientist, frontend engineer, SRE) has a recognizably different set. We've already seen team leads paste setup steps into Slack threads — that's the demand signal.

A bundle is conceptually "a versioned manifest of refs to other packages + a rules template + a starter `host.config.json` block". It is composition, not a runtime artifact.

The question is whether bundles deserve a first-class place in the data model alongside `mcp` and `skill`, or whether they should be a client-side concept layered on top.

The constraint: the `kind` column in `packages` is a hard CHECK constraint today (`kind IN ('mcp','skill')` in `services/portal-api/internal/store/migrations/0001_init.up.sql:36`). Adding a third kind is a real data-model change, not a code-only patch. The portal-api validator (`services/portal-api/internal/api/api.go:249`) and the kai client both hardcode the same two values.

## Decision

We will add **`bundle`** as a third package `kind`. Bundles are first-class registry citizens: they are searchable, versioned, signed (ADR-0009), and subscribable.

### Bundle manifest

```jsonc
{
  "kind": "bundle",
  "ref": "bundle/platform/data-science",
  "version": "1.4.0",
  "displayName": "Data Science starter",
  "description": "Postgres MCP, Jupyter Skill, plotting utilities, and house rules.",
  "contents": {
    "mcp": [
      { "ref": "mcp/platform/postgres",        "version": "^1.2.0" },
      { "ref": "mcp/platform/filesystem",      "version": "^1.0.0" },
      { "ref": "mcp/data/jupyter-runner",      "version": "^2.1.0" }
    ],
    "skill": [
      { "ref": "skill/data/notebook-workflow", "version": "^0.5.0" },
      { "ref": "skill/data/plotting",          "version": "^1.0.0" }
    ],
    "rules": {
      "source": "rules.yaml"        // shipped inside the bundle tarball
    },
    "memory": {
      "seed": "project.md"          // optional starter for .kai/memory/project.md
    }
  },
  "hostConfigPatch": {
    "ides": ["cursor", "claude"]    // suggested IDE targets; merged into host.config.json
  }
}
```

### Installation semantics — `kai bundle install <ref>`

1. Resolve the bundle's manifest from portal-api.
2. Resolve every nested `mcp` and `skill` ref to a concrete version (respecting `^`/`~` constraints).
3. **In a project** (`.kai/host.config.json` present):
   - Merge the resolved package list into `host.config.json`'s `packages`.
   - Copy `rules.yaml` into `.kai/rules.yaml` (refuses to overwrite without `--force`).
   - Seed `.kai/memory/project.md` if absent.
   - Apply `hostConfigPatch` to `ides`.
   - Re-run `kai host install` and `kai rules sync`.
4. **Outside a project**: refuse with a clear "bundles only apply to projects; run `kai host init` first" message.

### Versioning

Bundles follow semver. A bundle's version bumps when its contents do; the registry recomputes a transitive lock at publish time, and the resulting hash is part of the version metadata so two `1.4.0`s with different transitive resolutions can't both exist.

### Database / API changes

- DB migration `0002_add_bundle_kind.up.sql`: `ALTER TABLE packages DROP CONSTRAINT ..., ADD CONSTRAINT kind_check CHECK (kind IN ('mcp','skill','bundle'));`
- `services/portal-api/internal/api/api.go:249` validator updated, plus everywhere `kind` appears in tests.
- A new table `bundle_contents (bundle_version_id, child_ref, child_constraint)` stores the manifest's nested refs, indexed both ways (for "what's in this bundle?" and "which bundles use this MCP?").
- New endpoint `GET /api/v1/bundles/:ns/:name/:version/resolved` returns the transitively resolved package set — used by `kai bundle install` and by the future portal-web bundle detail page.

### Discovery

Catalog UI: bundles get their own filter pill in the topbar (alongside MCP and Skill). Bundle detail page shows the resolved tree and a "what each child does" expand panel.

## Alternatives considered

### Alternative A: Client-side bundles, no schema change

A bundle is just a YAML file under `bundles/` in some shared repo; `kai bundle install ./bundles/data-science.yaml` reads it locally.

- Pros: zero backend change; cheapest to ship.
- Cons: no central catalog, no versioning, no signing path. Each team forks its own copy and they drift. Discovery requires knowing where to look.
- Why rejected: bundles are most valuable when they're shareable and discoverable, which means they belong in the registry.

### Alternative B: Treat bundles as a special-cased Skill

Encode bundles as Skills whose manifest happens to list dependencies.

- Pros: no migration; reuses skill plumbing.
- Cons: pollutes the skill kind with a semantically different concept; UI filters become awkward ("show me Skills that are actually bundles"); skill-specific tooling (Skills get installed under an IDE's skills directory) would fire on bundles inappropriately.
- Why rejected: overloading a kind for two purposes is the kind of "save 50 lines of code today, regret for years" decision the ADR process exists to avoid.

### Alternative C: Bundles as a tag (`tag=bundle` on a Skill)

- Pros: no schema change at all.
- Cons: tags are advisory; queries become string-matching ("WHERE tags @> ARRAY['bundle']") which is slower and offers no integrity. No way to enforce "a bundle must have `contents`".
- Why rejected: same overload concern as B, but worse — even the type system gives up.

### Alternative D: Separate `bundles` table, separate API surface

`packages` stays as-is; bundles get their own table and routes.

- Pros: clean separation; no DB constraint change.
- Cons: doubles the search surface ("did you mean the `postgres` MCP or the `postgres` bundle?"); duplicates subscription / approval / audit plumbing; the portal-web catalog component would have to merge two stores.
- Why rejected: bundles benefit from sharing the package lifecycle (versioning, approval, audit, subscriptions). Forking the table makes us reimplement all of that.

## Consequences

- **Positive**:
  - One-command role onboarding is real, not aspirational: `kai host init --bundle bundle/platform/data-science`.
  - Bundles get the registry's existing benefits for free: signing (ADR-0009), approval gates, subscriptions, audit trail.
  - Teams can publish their own bundles privately (e.g., `bundle/payments/onboarding`).
- **Negative / risk**:
  - **Migration touches the production CHECK constraint**, which is a brief schema lock. Mitigated by running it during a maintenance window or with `CONCURRENTLY` patterns where the planner allows.
  - **Transitive version resolution can produce conflicts** (bundle A wants `^1.0`, bundle B wants `^2.0`). v1 will refuse to install conflicting bundles with a clear diff; we explicitly do not attempt resolution magic. Users either pick one or upgrade the lagging bundle.
  - **Update churn for the catalog** — every place that hardcodes `mcp | skill` needs to expand. We accept this one-time refactor cost.
- **Follow-ups required**:
  - Migration `0002_add_bundle_kind.up.sql` + matching `.down.sql`.
  - Validator + handler updates across `services/portal-api/`, `services/mcp-registry/`, `cli/kai/internal/client/`.
  - `cli/kai/internal/cli/bundle.go` — new subcommand.
  - Portal-web: filter pill, bundle detail page, "Contents" tree component.
  - Seed data: one canonical bundle per common role (`data-science`, `frontend`, `sre`, `golang-service`) under namespace `platform`.

## References

- [ADR-0005](0005-project-ai-host.md) — bundles install into `.kai/host.config.json`.
- [ADR-0006](0006-cross-ide-rule-generation.md) — bundles ship a `rules.yaml` source.
- [ADR-0009](0009-publish-pipeline-signing.md) — bundles flow through the same signing gate as MCP servers and Skills.
