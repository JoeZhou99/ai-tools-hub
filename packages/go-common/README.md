# packages/go-common

> Shared Go libraries used by `portal-api`, `skills-registry`, and `kai`.

## Status

**Skeleton only.** Implementation lands in M1, organically — we extract code only after the second consumer needs it (the "Rule of Three" for shared libraries).

## Anticipated submodules

| Path | Concern |
|---|---|
| `audit/` | Structured audit-event emitter (Loki / file fallback) |
| `auth/` | JWT validation, OIDC discovery, claim mapping |
| `errors/` | Typed error envelope used in API responses |
| `logging/` | zerolog wrapper with request-scoped fields |
| `httpx/` | echo middleware: request id, recovery, panic logging, CORS |
| `version/` | Build-time version stamping (`-ldflags '-X .Version=...'` integration) |

## Layout (target)

```
go-common/
├── BUILD.bazel
├── audit/
├── auth/
├── errors/
├── logging/
├── httpx/
├── version/
└── README.md
```

## Conventions

- Every package owns its own `BUILD.bazel` (gazelle-generated).
- Public API has [godoc](https://pkg.go.dev/) on every exported symbol.
- No package may depend on `services/*` — only the other way round.
- Unit tests are co-located in `*_test.go`; table tests preferred.

## Don't do this

This package is not a dumping ground for "useful Go utilities". Add code only when:

- Two or more services need it, **and**
- The behavior is simple enough to share without leaking abstractions.

If only one service needs it, keep it in that service's `internal/`.
