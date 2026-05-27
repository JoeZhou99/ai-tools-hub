# ADR-0010: MCP sandbox runtime

- **Status**: Proposed
- **Date**: 2026-05-11
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @security, @ai-platform, @staff-engineers

## Context

An MCP server is, today, an arbitrary executable the IDE launches as a child process with the user's full ambient privileges. An installed `mcp/community/something` can read `~/.ssh/`, exfiltrate to any host, write to any path, and rummage in other repos on the laptop. The shared `node_modules` problem at the OS level.

The current mitigation is approval and signing (ADR-0009) — "we've decided this server is okay to run." That moves the trust boundary but doesn't enforce it. An approved server with a compromised dependency still has full ambient privilege the moment it executes.

We need a runtime that defaults MCP servers to least-privilege: declared filesystem allow-lists, declared network egress, no shell escape, no access to other repos. The declaration belongs in the manifest so reviewers can see "this server reads `$HOME/.aws/credentials`" before approving it.

The cross-platform problem is real. We must support macOS (developer laptops), Linux (CI runners and Linux laptops), and Windows (a non-trivial minority). Sandboxing primitives differ on every OS:

- Linux: landlock (5.13+) for filesystem; seccomp-bpf for syscalls; namespaces for net.
- macOS: `sandbox-exec` with a `.sb` policy (technically deprecated but stable for ~a decade).
- Windows: AppContainer / Job Objects.

A pure-Go cross-platform sandbox abstraction doesn't exist off the shelf. We will build a thin one.

## Decision

We will introduce a **sandbox manifest spec** that every MCP package declares, and a **per-OS launcher** in the `kai` CLI that enforces it at process start. The sandbox is the default; opt-out exists but is loud.

### Sandbox manifest (per MCP package)

```jsonc
{
  "sandbox": {
    "schemaVersion": 1,
    "filesystem": {
      "read":  ["$WORKSPACE", "$HOME/.cache/<package-name>"],
      "write": ["$HOME/.cache/<package-name>"],
      "deny":  ["$HOME/.ssh", "$HOME/.aws", "$HOME/.config/gh"]
    },
    "network": {
      "egress": ["api.openai.com:443", "api.anthropic.com:443"],
      "denyByDefault": true
    },
    "exec": {
      "allowSubprocesses": false       // most MCPs don't need to fork
    },
    "env": {
      "passthrough": ["LANG", "TZ"],
      "explicit":    ["OPENAI_API_KEY"]
    }
  }
}
```

- `$WORKSPACE` resolves to the project root (the directory containing `.kai/`); `$HOME` is the OS home. Path templating is intentionally minimal — no shell expansion, no arbitrary variables.
- Deny rules always win over allow.
- `network.egress` accepts host:port; CIDR is rejected to keep the policy auditable. A future iteration may add CIDR with explicit reviewer sign-off.
- A package with **no** `sandbox` block runs unsandboxed AND `kai install` requires `--accept-unsandboxed` to proceed. We never silently relax the default.

### Per-OS enforcement

| OS | Mechanism | Layer |
|---|---|---|
| Linux | `landlock` for filesystem; `seccomp-bpf` for the syscall denylist; `unshare(CLONE_NEWNET)` + an `nftables` egress filter for network | child-process pre-exec |
| macOS | `sandbox-exec` with a generated `.sb` profile; network egress via per-process Network Extension when present, else best-effort `pf` rule | child-process wrap |
| Windows | `AppContainer` with capability SIDs; network via Windows Filtering Platform | child-process wrap |

The Go code lives at `cli/kai/internal/sandbox/`:

```
sandbox/
├── manifest.go        // parser, validator, $WORKSPACE/$HOME resolution
├── launcher.go        // platform-agnostic Launch(manifest, exec, args) returning *exec.Cmd
├── launcher_linux.go  // landlock + seccomp + netns
├── launcher_darwin.go // sandbox-exec policy generator
├── launcher_windows.go// AppContainer wiring
└── reporting.go       // structured logs for every denied operation
```

Each backend implements the same interface; the abstraction is the *policy*, not the *enforcement primitive*. We deliberately do not paper over capability differences — a manifest that can't be honored on the host OS fails fast at install time with a clear message ("this package requires network egress controls; macOS support requires the optional Network Extension helper to be installed").

### Bypass and observability

- `kai install --accept-unsandboxed <ref>` — loud opt-out, logged, surfaced in `kai doctor`.
- `KAI_SANDBOX=off` env var — disables sandboxing for one invocation. Logged with stack info. Forbidden in CI by a sentinel check that `tools/lint:go` enforces in our own codebase; we can't stop users setting it on their laptops, but we can stop ourselves from accidentally shipping it.
- Every denied syscall / file access / connection attempt is captured to `~/.kai/logs/sandbox/<package>/<date>.jsonl` for the user to inspect when something breaks.

### Default policy

Packages without a `sandbox` block get one of two paths:

1. **Existing packages, pre-ADR-0010:** grandfathered with a `legacy-unsandboxed` label, visible in the catalog with a warning. Migration deadline: 6 months after this ADR's enforcement date; afterward `kai install` refuses.
2. **New packages, post-ADR-0010:** `kai publish` refuses to accept a manifest without a `sandbox` block. The publish-pipeline's scan stage (ADR-0009) treats missing sandbox as a hard block.

### Resource limits

Out of scope for v1. CPU / memory / filehandle limits are valuable but not the same threat-model as filesystem-and-network confinement; we'll address them in a future ADR if there's evidence of need. Adding cgroups complicates the Linux launcher significantly and has no clean macOS analog.

## Alternatives considered

### Alternative A: Container per MCP (Docker / Podman / Firecracker)

- Pros: strongest isolation; familiar mental model.
- Cons: requires every developer to run a container runtime locally, which is non-trivial on Mac (lima/colima friction) and a security non-starter on locked-down corporate Windows. Adds startup latency (hundreds of milliseconds per MCP boot) which agents notice. Filesystem sharing into the container creates a new bind-mount permission surface that's its own attack vector.
- Why rejected: ergonomics on developer laptops are unacceptable; we'd be solving a smaller problem (defense in depth) at the cost of the bigger one (anyone actually using sandboxing).

### Alternative B: WASM-only MCP runtime

- Pros: native sandboxing model; clean network/filesystem capabilities via WASI.
- Cons: would require every MCP author to ship a WASM build. Excludes any MCP that calls native libraries (drivers, browser automation, anything with C deps). Cuts the ecosystem off at the knees — the upstream MCP community ships native binaries.
- Why rejected: incompatible with the ecosystem we're integrating with.

### Alternative C: Trust the IDE's own sandboxing

- Pros: zero work for us.
- Cons: Cursor, Codex, Claude Code, Windsurf, Trae, OpenCode all have different sandbox stories — most have none at all. We'd ship the same MCP with different effective security depending on which IDE picked it up. The user can't reason about that.
- Why rejected: we control the launch; we should control the policy.

### Alternative D: Defer sandbox; rely on review + signing as the sole controls

- Pros: ships nothing extra; aligns with current state.
- Cons: collapses our security story to "trust the publisher". Approval review is shallow at scale (50–500 R&D users, hundreds of packages); without runtime enforcement, a single trusted publisher's dependency compromise has full laptop scope. This is exactly the lesson from event-stream / left-pad / xz.
- Why rejected: doesn't move us toward defense in depth.

### Alternative E: Single launcher in shell scripts, no cross-platform Go

- Pros: easier per-platform debugging.
- Cons: shell scripts are fragile across distros, exposed to PATH games, hard to test. Three independent codebases for the launcher would drift. Distribution becomes "the user must have bash on Mac, PowerShell on Windows, etc."
- Why rejected: cross-platform Go is what kai is already; the launcher should be no different.

## Consequences

- **Positive**:
  - Threat model becomes meaningful: a compromised MCP server can damage only what its manifest said it could.
  - Manifest is part of code review — security implications visible at PR time.
  - Cross-IDE consistency — same enforcement regardless of who launched the MCP.
  - Sandbox denials produce logs, so when "this MCP doesn't work anymore" reports come in, the root cause is one `tail -f` away.
- **Negative / risk**:
  - **Engineering cost is the largest of any ADR in this batch.** Per-OS launchers are nontrivial; macOS in particular has the `sandbox-exec` deprecation cloud hanging over it. Mitigated by a phased rollout: Linux first (highest leverage on CI runners), then macOS, then Windows; the unsandboxed path remains available during phase-in.
  - **Some MCPs will need broader policies than authors initially think.** Common pattern: a Postgres MCP that legitimately needs to read a unix socket the manifest didn't enumerate. Mitigated by `kai sandbox suggest <package>` — runs the MCP in record mode, observes accesses, emits a draft policy for the author to review.
  - **macOS `sandbox-exec` is officially deprecated.** Apple has shown no signs of removing it for years; if they do, our fallback is the Endpoint Security framework, which requires entitlements we'd need to negotiate. Pre-emptive work: build a thin abstraction so swapping the macOS backend is one file.
  - **Windows AppContainer expertise is sparse on the team.** Likely first delivery slips here; we will accept "Linux + macOS by GA, Windows in the following minor" if necessary, and the splash should reflect that.
- **Follow-ups required**:
  - JSON Schema for the `sandbox` block, vendored.
  - `cli/kai/internal/sandbox/` package per the layout above.
  - `kai sandbox suggest` subcommand.
  - Publish-pipeline scanner update (ADR-0009 stage 3) to fail packages without a `sandbox` block once the grace period ends.
  - Doc: "Writing a sandbox manifest" with worked examples for the seed packages.
  - Migration: every existing seed package in `services/portal-api/internal/store/seed/seed.sql` gets a manifest in the same PR that enables enforcement.

## References

- [Linux landlock(7)](https://www.kernel.org/doc/html/latest/userspace-api/landlock.html)
- [Linux seccomp(2)](https://man7.org/linux/man-pages/man2/seccomp.2.html)
- [Apple sandbox-exec / SBPL](https://reverse.put.as/wp-content/uploads/2011/09/Apple-Sandbox-Guide-v1.0.pdf) (community docs; Apple's own are sparse)
- [Windows AppContainer](https://learn.microsoft.com/en-us/windows/win32/secauthz/appcontainer-isolation)
- [ADR-0009](0009-publish-pipeline-signing.md) — scanner enforces manifest presence; signing covers integrity, sandbox covers runtime confinement.
- [ADR-0007](0007-memory-layer.md) — `mcp/platform/memory` is an explicit early target for sandboxing because its filesystem footprint is small and well-defined.
