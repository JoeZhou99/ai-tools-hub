# skills-registry

> Thin in-house registry for Agent Skills (`SKILL.md` + bundled scripts/assets), compatible with the [agentskills.io](https://agentskills.io/) open standard.

## Status

**M1 read-only.** All five read endpoints below are implemented and exercised
end-to-end in `tools/e2e-m1.sh`. Direct write (`POST /versions`) returns 405
with a hint pointing publishers at portal-api — there is exactly one source of
truth for publish in M1.

## Why a separate registry?

Skills and MCP servers are different beasts:

- An **MCP server** is executable code (npm/pypi/OCI artifact) plus a manifest.
- A **Skill** is a folder containing a `SKILL.md` (YAML frontmatter + body) and optional scripts/assets, intended to be loaded directly into an agent's prompt context.

Distributing skills via the MCP registry would conflate two distinct contracts. We mirror the conceptual split made by the broader ecosystem (agentskills.io is to skills what the MCP Registry is to servers).

## Responsibilities

- Store skill metadata (`name`, `description`, `tags`, `version`, `owner_team`, `visibility`).
- Store the skill payload as a tarball in MinIO.
- Serve list / detail / archive download endpoints.
- Maintain v1 of the agentskills.io schema; track that standard's evolution.

## Tech stack (target)

| Concern | Choice |
|---|---|
| Language | Go (matches `portal-api` and `kai`) |
| HTTP framework | `labstack/echo` |
| Storage | Postgres for metadata, MinIO for tarballs |
| Build | `rules_go` + `rules_oci` |

## Endpoints (planned)

```
GET   /skills/v1/skills                                          # list
GET   /skills/v1/skills/{ns}/{name}                              # latest version + meta
GET   /skills/v1/skills/{ns}/{name}/{ver}/manifest               # SKILL.md frontmatter
GET   /skills/v1/skills/{ns}/{name}/{ver}/archive                # 302 → MinIO presigned URL
POST  /skills/v1/skills/{ns}/{name}/versions                     # publish (auth required)
```

The CLI consumes these to materialize skills under each IDE's expected path. Per ADR-0011, kai writes the client's native path at the requested scope (user or project); see that ADR for the full matrix. Examples for user scope:

- Cursor: `~/.cursor/skills/<ns>/<name>/`
- Codex: `~/.codex/skills/<ns>/<name>/` (experimental — needs `codex --enable skills`)
- Claude Code: `~/.claude/skills/<ns>/<name>/`

(See architecture canvas §6.)

## Why not piggyback on the MCP Registry's storage?

Spec hygiene. v0.1 of the MCP Registry was scoped to MCP servers — extending it for Skills would be a private fork divergence with no upstream contract to track. Our thin registry keeps the agentskills.io contract clean.
