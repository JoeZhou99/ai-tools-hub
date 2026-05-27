# ADR-0002: Monorepo with Bazel + Bzlmod

- **Status**: Accepted
- **Date**: 2026-04-27
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @ai-platform-platform, @sre, @devex

## Context

`ai-tools-hub` will host code across at least three languages and one OCI build path:

- **Go** — `kai` CLI and most backend services (`portal-api`, `mcp-registry`, `skills-registry`)
- **TypeScript / Next.js** — `portal-web`
- **Python** — auxiliary tooling, possibly `publish-pipeline` scanners
- **OCI images** — every backend service ships as a container

We expect ~6 services + 1 CLI + 3 shared packages, growing to 10–15 components by GA. We need:

- One canonical build with reproducible artifacts (auditability for security signing).
- Consistent dependency graphs across languages (a shared proto / OpenAPI lib touches Go and TS simultaneously).
- Hermetic CI — no "works on my machine".
- A path to remote build cache when CI minutes start hurting.

## Decision

We will adopt **Bazel 7.x with Bzlmod** (`MODULE.bazel`) as the single build system for the entire repository. Specifically:

- `rules_go` + `gazelle` for Go services and the CLI.
- `aspect_rules_js` + `aspect_rules_ts` for the Next.js portal (with pnpm under the hood).
- `rules_python` for Python tooling.
- `rules_oci` for container images, replacing `rules_docker`.
- `buildifier_prebuilt` for `BUILD.bazel` formatting in CI.

Bzlmod is preferred over the legacy `WORKSPACE` because it is the [supported path going forward](https://bazel.build/external/migration) and yields hermetic dependency resolution per `MODULE.bazel`.

The skeleton phase ships `MODULE.bazel` with `bazel_dep` lines commented out — they get enabled in M1 when there is actual code to build.

## Alternatives considered

### Alternative A: pnpm workspace + Turborepo

- Pros: Best-in-class TS DX, fast cold start, low learning curve.
- Cons: First-class only for JS/TS. Go and Python become second-class with `task`/`make` shims. No hermetic image builds.
- Why rejected: We have more Go than TS; making Go a second-class citizen is wrong for our weights.

### Alternative B: Mixed multi-language with `Makefile` / `just` glue

- Pros: Each subtree uses its native build (`go build`, `pnpm`, `poetry`); no global learning curve.
- Cons: No global dependency graph (refactoring `packages/proto/` won't auto-rebuild downstream Go and TS); cache duplication across languages; CI matrix explodes.
- Why rejected: Loss of cross-language dependency graph hurts us most where it matters: shared schemas.

### Alternative C: Buck2

- Pros: Modern, fast, Rust-implemented.
- Cons: Smaller ecosystem (fewer rule sets), less battle-tested for Next.js, less internal expertise to draw on.
- Why rejected: Bazel's rule ecosystem (`rules_go`, `aspect_rules_ts`, `rules_oci`) is more mature for our specific stack today.

### Alternative D: Nx

- Pros: Strong DX; great for TS-heavy stacks.
- Cons: Like Turborepo, JS-first; non-JS plugins are thinner.
- Why rejected: Same weights as A.

## Consequences

- **Positive**:
  - Single command `bazel build //...` builds everything.
  - Hermetic builds make security signing & SBOM straightforward.
  - Remote cache (via `--remote_cache`) lets CI scale linearly with workers.
  - `gazelle` keeps Go BUILD files in sync automatically; aspect rules give equivalent ergonomics for TS.
- **Negative / risk**:
  - Bazel learning curve. Mitigated by strict templates in [tools/](../../tools/) and onboarding docs.
  - `BUILD.bazel` files are extra surface area to maintain. Mitigated by `gazelle` and `aspect_rules_ts` codegen.
  - Some npm packages have fragile Bazel integration. Mitigated by `aspect_rules_js`'s pnpm-based approach which has been stable since 2024.
- **Follow-ups**:
  - ✅ M2 done: `bazel build //...` green for all 4 Go binaries (`kai`, `portal-api`, `mcp-registry`, `skills-registry`) using `rules_go` 0.60 + `gazelle` 0.50 + Go SDK 1.24.12.
  - ✅ M2 done: CI runs `bazel build //... && bazel test //... && buildifier_check`, plus a `tools/check-bazel-deps.sh` guardrail that asserts the aggregator `go.mod` (workaround for gazelle's single-`from_file` constraint) tracks every per-service `go.mod`.
  - ✅ M2 done: `bazel run //:lint` aggregates four language linters — buildifier (BUILD files), shellcheck v0.10.0 (shell scripts), golangci-lint v2.5.0 (Go), biome 1.9.4 (TypeScript/JSON). All binaries except biome are hermetic per-platform tarballs via `http_archive`; biome uses the npm-installed binary until M3 wires `aspect_rules_ts`. CI now runs the full lint suite with `--fail-fast`. `tools/format.sh` provides a matching auto-fix entrypoint.
  - M3: stand up remote cache (likely BuildBuddy or self-hosted) and wire up `.bazelrc`'s `config:remote-cache`.
  - M3: enable Bazel-based container builds via `rules_oci`, then cosign-sign and SBOM-attest each image. Once that's stable, the Dockerfile in each service folder can shrink to a wrapper or be deleted.
  - M3: bring `services/portal-web` under `aspect_rules_js` + `aspect_rules_ts`. Today it's still `next build`; the JS dependency graph has not yet justified the bzlmod surface area.

### Aggregator workaround (M2)

`gazelle` 0.50 only allows **one** `go_deps.from_file` tag per Bazel module, so we cannot point it at each per-service `go.mod` directly ([gazelle#1658](https://github.com/bazel-contrib/bazel-gazelle/issues/1658)). The fix:

- `tools/bazel-deps/go.mod` is a synthetic module that re-imports every direct dep used anywhere in the monorepo.
- `tools/check-bazel-deps.sh` (run in CI) refuses to merge if any per-service `go.mod` pins a different version than the aggregator.
- When a service adds a dep: edit `tools/bazel-deps/aggregator.go` + `go.mod`, run `cd tools/bazel-deps && GOWORK=off go mod tidy`, then `bazel mod tidy && bazel run //:gazelle`.

The daily `go build` workflow keeps using `go.work`, so this aggregator is invisible to inner-loop development.

## References

- [Canvas §2: Service inventory](../architecture/mcp-skills-platform-architecture.canvas.tsx)
- [Bazel migration guide to Bzlmod](https://bazel.build/external/migration)
- [Aspect rules_ts](https://docs.aspect.build/rules/aspect_rules_ts/)
- [rules_oci](https://github.com/bazel-contrib/rules_oci)
