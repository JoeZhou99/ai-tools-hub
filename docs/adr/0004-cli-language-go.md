# ADR-0004: `kai` CLI in Go

- **Status**: Accepted
- **Date**: 2026-04-27
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform-backend, @devex

## Context

`kai` is the developer-facing tool that every R&D engineer will install on their workstation. Its responsibilities (see [canvas §5](../architecture/mcp-skills-platform-architecture.canvas.tsx)):

- Login via OIDC device flow against the corporate IdP.
- Search the registry, install MCP servers and Skills.
- Edit IDE config files **non-destructively** (Cursor `mcp.json`, Codex `config.toml`, Claude Code `settings.json`).
- Sync subscriptions; diagnose drift.

Hard requirements:

1. **Single-binary distribution** — must work on macOS Intel/Apple Silicon, Linux x86_64/arm64, Windows x86_64 with no runtime dependency. Engineers can `curl | sh` a release tarball; no `python3` / `node` / `brew` prerequisites.
2. **Fast startup** — sub-100ms cold start (CLI invoked many times per session by IDE adapters).
3. **OS keychain integration** — store auth tokens in macOS Keychain / Linux libsecret / Windows Credential Manager.
4. **TOML + JSON merging** — non-destructive edit of complex config files.

## Decision

We will write `kai` in **Go (1.23+)**, using:

- [`spf13/cobra`](https://github.com/spf13/cobra) for command/subcommand routing.
- [`charmbracelet/bubbletea`](https://github.com/charmbracelet/bubbletea) for interactive prompts (login, search picker).
- [`pelletier/go-toml/v2`](https://github.com/pelletier/go-toml) for AST-preserving TOML edits.
- `encoding/json` + a small AST-style merger for `mcp.json` (jsonc handling stub for v2).
- [`zalando/go-keyring`](https://github.com/zalando/go-keyring) for OS keychain.
- [`coreos/go-oidc`](https://github.com/coreos/go-oidc) for OIDC device flow.

Builds via `rules_go` produce statically linked binaries for all 5 target platform/arch combos.

## Alternatives considered

### Alternative A: Rust

- Pros: Equally fast; even smaller binaries; modern type system.
- Cons: Smaller pool of internal Rust contributors; OIDC and keychain libraries less mature than Go's; `pelletier/go-toml`'s AST round-tripping for `config.toml` is more complete than `toml_edit` for our use case (preserves comments and ordering precisely).
- Why rejected: Marginal technical wins, real organizational cost.

### Alternative B: TypeScript / Node.js with `pkg` or `bun build`

- Pros: Same language as `portal-web`; rich ecosystem.
- Cons: Bundled binaries are large (~50-80MB); cold-start is slow (200ms+); OS keychain requires native modules; cross-compilation is fragile.
- Why rejected: Fails requirement 1 (single binary) and 2 (startup).

### Alternative C: Python with `pyinstaller` / `nuitka`

- Pros: Wide ecosystem; quick prototyping.
- Cons: Same startup and binary-size concerns as TS; `pyinstaller` builds break frequently across OS/arch combos.
- Why rejected: Same as B.

### Alternative D: Shell scripts wrapping `curl`

- Pros: Trivially distributable.
- Cons: Cross-platform shell is a tarpit (Windows!); can't do interactive UIs; can't safely merge JSON/TOML.
- Why rejected: Doesn't meet basic requirements.

## Consequences

- **Positive**:
  - One language for both the CLI and most backend services; shared code lives in `packages/go-common/`.
  - Build infra reuses `rules_go` already adopted by the registry fork (ADR-0003).
  - Cross-compilation is a Bazel one-liner via `rules_go`'s built-in toolchains.
- **Negative / risk**:
  - Go's TUI ecosystem is good but not as polished as Rust's `ratatui`. Mitigated by `bubbletea` being battle-tested at Charmbracelet's scale.
  - JSON merging needs careful design to preserve user comments in `mcp.json`. Mitigated by tracking `managed_by: "kai"` markers and writing a dedicated merger module with thorough golden tests.
- **Follow-ups**:
  - M1 task: scaffold cobra command tree, OIDC device flow, keychain integration.
  - M1 task: implement Cursor + Codex IDE adapters (the rest in M2/M3).
  - Decide release distribution channel (internal HTTPS download? Homebrew tap? Both?) — separate ADR.

## References

- [Canvas §5 (CLI) and §6 (IDE adapter matrix)](../architecture/mcp-skills-platform-architecture.canvas.tsx)
- [cobra](https://cobra.dev)
- [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)
