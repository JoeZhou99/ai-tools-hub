# packages/ts-common

> Shared TypeScript libraries used by `portal-web` and any future TS consumer (browser extension, VS Code extension).

## Status

**Skeleton only.** Implementation lands in M2 alongside `portal-web`.

## Anticipated submodules

| Path | Concern |
|---|---|
| `client/` | Generated REST client from `packages/proto/openapi/portal-api.yaml` |
| `types/` | Shared types (`Package`, `Version`, `Team`, etc.) re-exported from generated code |
| `formatters/` | Date / size / version formatting helpers |
| `errors/` | API error envelope types matching the Go `errors/` package |

## Layout (target)

```
ts-common/
├── BUILD.bazel
├── package.json
├── tsconfig.json
├── src/
│   ├── client/
│   ├── types/
│   ├── formatters/
│   ├── errors/
│   └── index.ts
└── README.md
```

## Build

```bash
bazel build //packages/ts-common:lib
```

## Don't do this

- No React components here — those live in `portal-web/components/`.
- No Node-specific code — keep this isomorphic so a browser extension can consume it.
- Generated files are not committed; regenerate via `bazel build //packages/proto:ts_client`.
