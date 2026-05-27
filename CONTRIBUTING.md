# Contributing to ai-tools-hub

Welcome. This guide describes how we collaborate on the platform codebase.

## TL;DR

1. Branch from `main`, name it `<type>/<scope>-<short-desc>` (e.g. `feat/cli-install-cursor`).
2. Make your change. Add or update tests.
3. Open a PR against `main`. Reference an ADR if you change architecture.
4. CI must be green. At least one CODEOWNER must approve.
5. Squash-merge. Commit subject should follow [Conventional Commits](https://www.conventionalcommits.org/).

## Branching model

We use trunk-based development with short-lived feature branches:

| Type prefix | When to use |
|---|---|
| `feat/`     | New feature |
| `fix/`      | Bug fix |
| `chore/`    | Tooling, deps, refactors with no behavior change |
| `docs/`     | Docs-only changes (READMEs, ADRs) |
| `test/`     | Tests only |
| `perf/`     | Performance optimization |
| `revert/`   | Reverts |

Long-lived release branches (`release/X.Y`) are cut at GA milestones only.

## Commit messages

We enforce [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/):

```
<type>(<scope>): <subject>

<body — what & why, NOT how>

<footer — refs / breaking changes>
```

Examples:

```
feat(cli): add `kai install` for Cursor adapter
fix(portal-api): close DB tx on auth failure path
docs(adr): add 0005 for cosign signing approach
```

Allowed scopes: `cli`, `portal-api`, `portal-web`, `mcp-registry`, `skills-registry`, `publish-pipeline`, `proto`, `deploy`, `docs`, `bazel`, `ci`.

## Architecture changes — ADRs

Anything that meets ANY of these criteria requires an ADR in [docs/adr/](docs/adr/) before code lands:

- Adds/removes/replaces a service or major component
- Changes a public API contract (REST, gRPC, CLI flag)
- Changes the build system, deployment topology, or storage backend
- Introduces a new programming language to the repo
- Changes auth, signing, or audit semantics

Use [docs/adr/0000-template.md](docs/adr/0000-template.md). Number monotonically; never renumber a published ADR.

## Code review

- One CODEOWNER approval is required (see [CODEOWNERS](CODEOWNERS)).
- Security-sensitive paths require an additional `@org/security` review.
- Reviewers should respond within **1 business day**; ping `#ai-platform-help` if stale.
- Authors: keep PRs under ~400 lines diff when possible. Split otherwise.

## Build & test

The skeleton phase has no buildable code yet. Once M1 lands:

```bash
bazel build //...
bazel test  //...
bazel run   //cli/kai
```

Local development helpers will live in [tools/](tools/) and [deploy/local/](deploy/local/).

## Reporting issues

- Use [.github/ISSUE_TEMPLATE/bug.md](.github/ISSUE_TEMPLATE/bug.md) for bugs.
- Use [.github/ISSUE_TEMPLATE/feature.md](.github/ISSUE_TEMPLATE/feature.md) for proposals.
- Security vulnerabilities: email `security@org.internal` — do **not** open a public issue.

## Code of conduct

Be kind, be specific, focus on the work. We follow the standard [Contributor Covenant](https://www.contributor-covenant.org/version/2/1/code_of_conduct/).
