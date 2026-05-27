# kai

> The single-binary CLI that brings every developer's IDE in sync with the platform.

## Install

```fish
# Latest (recommended)
curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | bash

# Pin a version
curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | KAI_VERSION=v0.1.0 bash

# Custom install dir
curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/install.sh | KAI_INSTALL_DIR=$HOME/bin bash
```

Requires internal network / VPN to reach the CDN. Installs `kai` to `/usr/local/bin` if writable, else `~/.local/bin`. macOS `com.apple.quarantine` is cleared automatically.

Re-running the installer is **idempotent** (no caches, no leftover state). Without `KAI_VERSION` it follows `latest/`, so it doubles as an upgrade command. The CLI itself also nudges you to upgrade on startup when a newer build is on the CDN (checked at most once per 24h; set `KAI_NO_UPGRADE_CHECK=1` to silence).

## Uninstall

```fish
# Interactive (asks before deleting)
curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/uninstall.sh | bash

# Unattended
curl -fsSL https://test-cdn-frontend.ksher.cn/tools/kai/uninstall.sh | KAI_UNINSTALL_YES=1 bash
```

Removes the `kai` binary and `~/.config/kai/` (login token, secrets, upgrade-check cache). **Does not touch IDE configs** — MCP/Skill packages you already installed stay where they are. Run `kai subscriptions` then `kai uninstall <ref>` for each one if you want the IDEs cleaned up first.

## Why

Every R&D engineer should be able to:

- Search for a vetted MCP server or Agent Skill.
- Install it into Cursor / Codex / Claude Code with one command.
- Publish their own internal tooling for their team to discover.
- Stay in sync with the latest approved versions.

`kai` is the connective tissue between the registries and the developer's local IDEs. Server-side governance (search, approval, audit) is handled by `portal-api`; this tool is the user-facing edge.

## Commands

| Command | Purpose |
|---|---|
| `kai login` | OIDC device flow against the corporate IdP; token cached in OS keychain |
| `kai logout` | Clear cached credentials |
| `kai whoami` | Show current user, team, default IDE |
| `kai search <query>` | Aggregate search across MCPs and Skills |
| `kai install <ref>` | Install a package — see "Refs" below |
| `kai uninstall <ref>` | Reverse of install |
| `kai sync` | Re-materialize all subscribed packages into all detected IDEs |
| `kai subscribe <ref>` / `unsubscribe <ref>` | Manage automatic-update subscriptions |
| `kai publish <path>` | Submit a package for publish (triggers approval workflow) |
| `kai doctor` | Diagnose IDE config drift, broken refs, missing secrets |
| `kai secret set <name>` | Store a per-package secret in OS keychain |
| `kai version` | Self-version + check for updates |

### Ref grammar

```
<kind>/<namespace>/<name>[@<version>]
```

Examples:

```
mcp/team-pay/db-tool
mcp/team-pay/db-tool@1.4.0
skill/team-fe/code-review
```

### Common flags

```
--ide        cursor | codex | claude | copilot | all       (default: all detected)
--scope      user | project                                  (default: user)
--registry   <url>                                           (override; default: corporate)
--json       Machine-readable output for scripting
--dry-run    Show planned changes; touch nothing
```

## IDE adapter design

The CLI never overwrites a user's config wholesale. Each adapter implements:

```go
type Adapter interface {
    // Detected on PATH / standard config locations
    Detect() (bool, error)

    // Read the current config and produce a structured form
    Load() (*Config, error)

    // Apply a managed change (add/remove/update) without touching unmanaged keys
    Apply(plan Plan) error

    // For kai doctor
    Verify() ([]Drift, error)

    // Where to materialize skill bundles
    SkillRoot(scope Scope) (string, error)
}
```

Initial implementations:

| IDE | Config path | Format | Scope = project |
|---|---|---|---|
| Cursor | `~/.cursor/mcp.json` | JSON | `<repo>/.cursor/mcp.json` |
| Codex | `~/.codex/config.toml` `[mcp_servers.*]` | TOML | `<repo>/.codex/config.toml` |
| Claude Code | `~/.claude/settings.json` | JSON | `<repo>/.claude/settings.json` |
| Copilot (VS Code) | VS Code settings; per-org policy URL | settings.json | n/a |

### Non-destructive merge invariants

1. Every key written by `kai` carries a `"managed_by": "kai"` marker.
2. On `Apply`, we **only** add/remove/update keys with that marker.
3. User-authored keys are never touched.
4. On `doctor`, we report any conflict (e.g. user-defined key colliding with a managed name).
5. `--dry-run` always works and prints a unified diff.

The TOML merger uses [`pelletier/go-toml/v2`](https://github.com/pelletier/go-toml)'s AST API to preserve comments and ordering. The JSON merger preserves trailing newlines and indentation by sniffing the existing file's style.

## Layout (M1 target)

```
kai/
├── BUILD.bazel
├── cmd/kai/main.go
├── internal/
│   ├── auth/         # OIDC device flow + keychain
│   ├── client/       # portal-api SDK
│   ├── ide/
│   │   ├── adapter.go
│   │   ├── cursor.go
│   │   ├── codex.go
│   │   ├── claude.go
│   │   └── copilot.go
│   ├── merge/
│   │   ├── json.go   # mcp.json merger
│   │   └── toml.go   # config.toml merger
│   ├── skill/        # tarball download + materialize
│   ├── plan/         # high-level Plan / Apply types
│   └── ui/           # bubbletea models
└── README.md
```

## Building

```bash
# Local dev binary
go build -o bin/kai ./cli/kai/cmd/kai
# or via Bazel
bazel build //cli/kai/cmd/kai

# Cross-platform release tarballs (manual, no CI)
./cli/kai/scripts/release.sh --dry-run     # local build into dist/, no upload
./cli/kai/scripts/release.sh v0.2.0        # tag + build + push to internal COS
```

## Distribution

Built tarballs (darwin/linux × amd64/arm64) live on the internal COS bucket and are served via CDN:

```
https://test-cdn-frontend.ksher.cn/tools/kai/
├── install.sh                     # the user-facing installer
├── uninstall.sh                   # cleanup script
├── latest/
│   ├── VERSION                    # plain-text pointer, e.g. "v0.1.0"
│   ├── kai_{darwin,linux}_{amd64,arm64}.tar.gz
│   └── checksums.txt
└── v0.1.0/                        # immutable per-version archive
    └── …
```

Release pipeline: `cli/kai/scripts/release.sh` wraps GoReleaser (configured in [`.goreleaser.yaml`](../../.goreleaser.yaml)) and uses the COS S3-compatible API. No CI — releases are run manually from a developer laptop with `COS_SECRET_ID` / `COS_SECRET_KEY` exported. See the script for the exact flow.
