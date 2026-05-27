# tools

> Repo-level helper scripts: format, lint, codegen, developer onboarding.

## Status

**Skeleton only.** Real scripts land alongside the code that needs them.

## Anticipated tools

| Path | Purpose |
|---|---|
| `format.sh` | Run buildifier (BUILD files), gofmt, prettier, ruff format |
| `lint.sh` | Run buildifier --lint, golangci-lint, biome / eslint, ruff |
| `codegen.sh` | Regenerate OpenAPI clients (Go + TS) from `packages/proto/` |
| `install-canvas.sh` | Copy `docs/architecture/*.canvas.tsx` into Cursor's workspace canvases dir |
| `bootstrap.sh` | First-time setup: install bazelisk, pnpm, golangci-lint, etc. |

## Conventions

- Every script is idempotent and safe to re-run.
- Every script supports `--help` and `--dry-run` where it makes sense.
- Scripts that modify files print a unified diff first when run with `--dry-run`.
- POSIX `sh`-compatible when possible; `bash` only when truly needed (and `set -euo pipefail`).

## Why a `tools/` directory and not Bazel targets?

Some operations (like copying files into the user's home directory or running `pnpm install` for the first time) don't fit Bazel's hermeticity model. Keeping them as plain shell scripts is more honest. Bazel-native equivalents (e.g. `buildifier` via `buildifier_prebuilt`) live in `BUILD.bazel` files and are invoked via `bazel run //tools:buildifier`.

## Don't put here

- Production code or service logic.
- Test helpers — those live next to their tests.
- Generated files — those live where their build target outputs them.
