# ADR-0011: kai install scopes for MCP servers and Agent Skills

- **Status**: Proposed
- **Date**: 2026-05-12
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform, @devx, @staff-engineers
- **Depends on**: [ADR-0005](0005-project-ai-host.md), [ADR-0006](0006-cross-ide-rule-generation.md)

## Context

`kai install` writes registry artifacts (MCP servers, Agent Skills) into the user's AI client config files. Today the adapter layer (`cli/kai/internal/ide/`) has three significant gaps:

1. **No project scope.** Every adapter's `ConfigPath()` returns a single user-home path. There is no way to install an MCP server into `<repo>/.mcp.json` or a Skill into `<repo>/.claude/skills/`, even though all three target clients support project-scope config officially. Team sharing — the most common enterprise use case — currently requires every developer to re-run `kai install` locally instead of just `git clone`.
2. **Stale Skill paths.** The Cursor adapter writes to `~/.cursor/skills-cursor/` (no such directory in the vendor docs) and the Codex adapter writes to `~/.codex/skills/` without surfacing that the feature is experimental and requires `codex --enable skills`. The user-scope path for Codex is correct; the project-scope path the vendor actually uses (`<repo>/.agents/skills/`) is absent. Cursor's real Skill paths are `~/.cursor/skills/` (or vendor-neutral `~/.agents/skills/`) and `<repo>/.cursor/skills/` (or `<repo>/.agents/skills/`); the suffix kai writes today is fabricated and is removed without migration — kai has no production users yet.
3. **Conflated scopes inside Claude Code.** `~/.claude.json` actually carries two scopes — top-level `mcpServers.<name>` (user-scope, shared across projects) and `projects.<abs-path>.mcpServers.<name>` (local-scope, machine + project-private). The adapter only writes the former, so a user who installs an MCP "for this project" actually pollutes every project they open with Claude Code.

Vendor reality, anchored to 2026-Q1/Q2 official docs:

| Client | MCP user | MCP project | Skill user | Skill project |
|---|---|---|---|---|
| Claude Code | `~/.claude.json` `mcpServers.<name>` | `<repo>/.mcp.json` `mcpServers.<name>` (trust prompt; in-git) | `~/.claude/skills/<name>/SKILL.md` | `<repo>/.claude/skills/<name>/SKILL.md` (nested discovery supported) |
| Cursor | `~/.cursor/mcp.json` `mcpServers.<name>` | `<repo>/.cursor/mcp.json` | `~/.cursor/skills/<name>/SKILL.md` (also reads `~/.agents/skills/`) | `<repo>/.cursor/skills/<name>/SKILL.md` (also reads `<repo>/.agents/skills/`) |
| Codex CLI | `~/.codex/config.toml` `[mcp_servers.<name>]` | `<repo>/.codex/config.toml` (requires repo trust; Codex ≥ 0.23.0 to avoid CVE) | `~/.codex/skills/<name>/SKILL.md` (**experimental**, requires `codex --enable skills`) | `<repo>/.agents/skills/<name>/SKILL.md` (scanned from cwd up to repo root, **experimental, same flag**) |

Key vendor-side findings that shape the design:

- **All three clients now follow the same SKILL.md spec** (Anthropic Agent Skills / agentskills.io). Frontmatter is `name` + `description` plus optional fields; the body is plain Markdown. No format translation is needed for any current target.
- **The on-disk paths still diverge.** Claude Code only reads `.claude/skills/`. Cursor reads both `.cursor/skills/` and the vendor-neutral `.agents/skills/`. Codex reads `~/.codex/skills/` at user scope but `.agents/skills/` at project scope. There is no single directory all three load today.
- **Codex Skills are still gated behind `--enable skills`** as of 2026-05; the path is real but the feature is opt-in. Codex also has a known bug where `.agents/skills/` symlinked into another location is not discovered (openai/codex#11314), so we cannot rely on symlink tricks.
- **Cursor has no documented user-scope Rules file** (User Rules live inside the application's settings UI). This is irrelevant for Skills — its Skills paths are well-defined — but matters when ADR-0006's rules generator considers user-scope.

The cross-IDE *rules* problem is already owned by [ADR-0006](0006-cross-ide-rule-generation.md) (one `.kai/rules.yaml` → six dialects). This ADR is about the orthogonal *artifact install* problem: where MCP servers and Skill bundles from the registry land on disk.

## Decision

We will give the `ide.Adapter` interface a first-class `Scope` dimension, replace fabricated paths with vendor-documented ones, and write each client's *native* path rather than relying on vendor-neutral aliases. `kai install` defaults to **project scope** (team-shareable, in-git), with `--scope user` as the opt-out. Enterprise-managed scope is explicitly out of scope for this ADR and tracked separately.

### 1. Adapter interface: add `Scope`

```go
type Scope string

const (
    ScopeUser    Scope = "user"
    ScopeProject Scope = "project"
)

type Adapter interface {
    Kind() Kind
    Detect() bool

    // MCPConfigPath returns the absolute path of the MCP config file for the
    // given scope. Project scope resolves to <git-root>/<vendor-path>;
    // returns ErrNoProject if cwd is not in a repo.
    MCPConfigPath(scope Scope) (string, error)

    // SkillRoot returns the absolute directory where Skill bundles are
    // materialized for the given scope, along with a Support value telling
    // the caller whether the install will actually be loaded by the client.
    SkillRoot(scope Scope) (path string, support SkillSupport, err error)

    SetServer(scope Scope, name string, entry ServerSpec) error
    RemoveServer(scope Scope, name string) (bool, error)
    ListManaged(scope Scope) ([]string, error)
}

type SkillSupport int
const (
    SupportNative       SkillSupport = iota // client loads SKILL.md as-is
    SupportExperimental                     // native, but gated by a vendor feature flag (e.g. Codex `--enable skills`)
    SupportNone                             // client has no Skill mechanism at this scope
)
```

- `ErrNoProject` is returned when `scope == ScopeProject` and cwd has no `.git` ancestor. `kai install` then prompts the user to either choose user scope or cd into a repo.
- `SupportExperimental` is not a failure; it triggers a printed notice telling the user which flag enables the feature on the client side.

### 2. Per-client scope matrix kai will support

| Client | MCP user | MCP project | Skill user | Skill project |
|---|---|---|---|---|
| Claude Code | `~/.claude.json` top-level `mcpServers` (Native) | `<repo>/.mcp.json` (Native) | `~/.claude/skills/` (Native) | `<repo>/.claude/skills/` (Native) |
| Cursor | `~/.cursor/mcp.json` (Native) | `<repo>/.cursor/mcp.json` (Native) | `~/.cursor/skills/` (Native) | `<repo>/.cursor/skills/` (Native) |
| Codex CLI | `~/.codex/config.toml` `[mcp_servers.<name>]` (Native) | `<repo>/.codex/config.toml` `[mcp_servers.<name>]` (Native; version-gated, see below) | `~/.codex/skills/` (Experimental — `codex --enable skills`) | `<repo>/.agents/skills/` (Experimental — same flag) |

Path-selection rules:

- **Each adapter writes the client's own native path**, not the vendor-neutral `.agents/skills/`. Even though Cursor and Codex both also read `.agents/skills/`, `kai doctor` needs an unambiguous signal: "we wrote `<repo>/.cursor/skills/foo/` and Cursor will load it" is easier to reason about than "we wrote `<repo>/.agents/skills/foo/` and three clients *might* load it." Writing into a shared `.agents/skills/` is rejected as Alternative C below.
- **Claude Code "local" scope** (`~/.claude.json` `projects.<abs-path>.mcpServers`) is *not* exposed as a separate kai scope. It collapses into project scope: when the user runs `kai install --scope project` in a Claude Code repo, kai writes `<repo>/.mcp.json` (team-shareable) rather than the local-scope entry (machine-private). Users who want machine-private installs can use `claude mcp add -s local` directly; kai does not need to own that surface.
- **Codex project scope is dangerous on old versions.** Before writing to `<repo>/.codex/config.toml`, the adapter shells out to `codex --version` and refuses to write if the version is below 0.23.0, citing the `.env` + `CODEX_HOME` CVE (Check Point Research 2025-08). The user can `--force` past this with a printed warning.
- **Codex Skills (both scopes) are `SupportExperimental`.** `kai install` proceeds normally but prints "Codex Skills are experimental; run `codex --enable skills` to activate them." `kai doctor` shows the flag state.
- **Cursor Skill at user scope is `SupportNative`**, but `kai install --scope user` for a Skill still warns that User Rules (a separate Cursor concept) have no documented filesystem path, in case the user expected to install Rules and not Skills.

### 3. No Skill format translation

Earlier drafts of this ADR proposed translating SKILL.md into `.cursor/rules/*.mdc` (Cursor) and `AGENTS.md` fragments (Codex). That translation is now removed: all three target clients load SKILL.md natively per the agentskills.io spec. Registry artifacts ship one SKILL.md and kai copies the bundle verbatim into each client's native directory.

This simplifies kai significantly:

- No translator package (`cli/kai/internal/ide/translate/` is **not** added).
- No lossy field mapping for `allowed-tools` / `disable-model-invocation`.
- `kai doctor` drift detection is a straight file-tree comparison, not a re-translate-then-diff.

If a future client lacks a native SKILL.md loader, we revisit the translator decision in a follow-up ADR rather than building speculative infrastructure now.

### 4. Things this ADR does NOT decide

- **Enterprise / managed scope.** Claude Code's `managed-settings.json` and Copilot's cloud policies are real, but they are MDM-deployed, not CLI-deployed. kai will not write managed-scope files. A separate ADR will cover generating *templates* IT can hand to Jamf/Intune.
- **Rules content.** [ADR-0006](0006-cross-ide-rule-generation.md) owns `.kai/rules.yaml` → `CLAUDE.md` / `.cursorrules` / `AGENTS.md` generation. Rules and Skills are different artifact types; kai writes them to different paths and they do not overlap.
- **MCP transport selection.** Whether to install a server as stdio vs HTTP is a per-server decision in the registry manifest, not a scope decision.
- **Plugin distribution.** Both Claude Code and Codex have a "plugins" mechanism that can ship Skills. kai will not target plugin paths in this iteration — they are a vendor distribution channel parallel to ours, not an install target.

## Alternatives considered

### Alternative A: Keep user scope only, document project install as "edit by hand"

- Pros: no interface change; ship today.
- Cons: forfeits the single most common enterprise ask ("git clone and have MCP + Skills"). Forces every team to write their own onboarding doc duplicating what kai already knows.
- Why rejected: project scope is the headline use case, not a nice-to-have. Punting it permanently makes kai a personal-dev tool rather than a platform.

### Alternative B: Keep fabricated Skill paths, log warnings, and hope vendors converge

- Pros: zero code change today.
- Cons: silent failure mode — users see successful installs that never load. `kai doctor` cannot distinguish "installed correctly" from "installed to a path the client doesn't read". Erodes trust in kai's diagnostics. No vendor has ever documented the fabricated suffix.
- Why rejected: silently producing non-functional installs is worse than refusing the operation.

### Alternative C: Write everything to the vendor-neutral `.agents/skills/`

- Pros: one directory, two of the three clients (Cursor, Codex) read it directly. Skill bundles in registries become portable across clients without per-target copies.
- Cons: Claude Code does **not** read `.agents/skills/` — it only reads `.claude/skills/`. The neutral path covers two of three targets. Workarounds (symlinking `.claude/skills/` → `.agents/skills/`) collide with Codex's known symlink-discovery bug (openai/codex#11314) and add a Windows junction-vs-symlink complication. `kai doctor` also loses precision: a single neutral path means we can't report "Cursor will load this" vs "Claude Code will load this" — we'd have to probe client behavior to know.
- Why rejected: the cross-client appeal is real but premature. The convergence is two clients deep, not three; symlinks aren't reliable; and writing native paths costs us only file copies, which kai is designed to do. If Claude Code adds `.agents/skills/` support, we revisit.

### Alternative D: Project scope only — no user scope at all

- Pros: simplest mental model ("kai installs are always team-shared").
- Cons: breaks the workflow of trying out an MCP server on a personal machine before publishing it. Also breaks `kai install` outside any repo, which is currently a supported flow.
- Why rejected: forces users to create a git repo just to evaluate an MCP server.

### Alternative E: Expose Claude Code's "local" scope as a third kai scope

- Pros: faithful 1:1 with the underlying client.
- Cons: three scopes is harder to teach, and "local" only exists on Claude Code — every other client would have to fake it. The collapsed model (project = team-shared, user = machine-wide) is what users actually reason about.
- Why rejected: kai's scope model should match user intent, not the union of every client's quirks. Power users who want local scope still have `claude mcp add -s local`.

### Alternative F: Translate SKILL.md into client-native rule formats

- Pros: future-proofs kai against clients that lack SKILL.md support.
- Cons: today's three targets all load SKILL.md natively; the translator would be code with no live consumer, validated against speculative future clients. Lossy mappings (`allowed-tools` → ???) would force product decisions we don't need to make yet.
- Why rejected: build it when a real client needs it.

## Consequences

- **Positive**:
  - Project-scope install becomes the default, so `git clone` of a repo with `<repo>/.mcp.json`, `<repo>/.claude/skills/`, `<repo>/.cursor/skills/`, and `<repo>/.agents/skills/` (the Codex project path) Just Works for the whole team — the primary enterprise win.
  - `kai doctor` becomes truthful: a "Skill installed" line maps 1:1 to a path the target client documents. `SupportExperimental` surfaces Codex's `--enable skills` requirement at install time, not after the user discovers it doesn't work.
  - Vendor reality is encoded once in adapters instead of leaking into every command.
  - Codex CVE risk is gated at the adapter, not left to user vigilance.
  - No translator means no lossy field mapping and no parser kai has to maintain.
- **Negative / risk**:
  - **Same Skill bundle is materialized in three native directories per repo** (`.claude/skills/`, `.cursor/skills/`, `.agents/skills/`). That's three copies on disk and three diffs in a PR. Mitigation: `.gitattributes` marks all three directories as `linguist-generated=true`; `kai install` prints exactly which paths it touched; `kai doctor` flags drift between copies (one being edited and the others not).
  - **Project scope writes files into the user's repo.** Users running `kai install` in a repo they don't own can be surprised by unstaged changes. Mitigation: `kai install` prints the file(s) it will modify and prompts unless `--yes` is passed; in non-tty mode it requires `--yes`.
  - **Codex `--enable skills` gate is invisible until the user starts Codex.** kai writes the files correctly but the client won't load them until the user enables the flag. Mitigation: install-time printed notice + `kai doctor` reading the user's Codex config to report flag state.
  - **`MCPConfigPath()` / `SkillRoot()` signature change** breaks every adapter and every caller. This is a one-shot break before kai has external integrations; the cost is paid once.
- **Follow-ups required**:
  - New issue: `kai doctor` drift detection comparing the three Skill bundle copies in a project.
  - New ADR: enterprise managed scope (Claude Code `managed-settings.json` template generation + MDM packaging guidance).
  - Update CLI docs and `kai install --help` to describe scope semantics, the project-scope default, and Codex's experimental gate.

## References

- [ADR-0005](0005-project-ai-host.md) — `.kai/` project home (where project-scope state lives).
- [ADR-0006](0006-cross-ide-rule-generation.md) — cross-IDE rule generation; this ADR is the artifact-install analogue.
- Vendor docs:
  - Claude Code MCP: <https://docs.claude.com/en/docs/claude-code/mcp>
  - Claude Code Skills: <https://code.claude.com/docs/en/skills>
  - Cursor MCP: <https://docs.cursor.com/context/model-context-protocol>
  - Cursor Skills: <https://cursor.com/docs/skills>
  - Codex Skills: <https://developers.openai.com/codex/skills>
  - Codex config: <https://developers.openai.com/codex/config-reference>
  - Codex AGENTS.md: <https://developers.openai.com/codex/guides/agents-md>
  - Codex symlink bug for `.agents/skills/`: <https://github.com/openai/codex/issues/11314>
  - Codex `.env` + `CODEX_HOME` CVE write-up: <https://research.checkpoint.com/2025/openai-codex-cli-command-injection-vulnerability/>
- Code paths to be touched:
  - `cli/kai/internal/ide/ide.go` — interface change (`MCPConfigPath(scope)`, `SkillRoot(scope)`, `SkillSupport`).
  - `cli/kai/internal/ide/{cursor,codex,claude}.go` — per-adapter scope wiring; replace fabricated paths with vendor-documented ones.
  - `cli/kai/internal/ide/gitroot.go` (new) — locate `<repo>` via walking up to `.git`.
  - `cli/kai/internal/cli/install.go` — `--scope` flag, default project, prompt on file modification.
  - `cli/kai/internal/cli/doctor.go` — report `SupportExperimental` state and Codex flag state.
