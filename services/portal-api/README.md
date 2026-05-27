# portal-api

> The aggregator BFF for the platform. Search, publish, approval, audit, teams.

## Status

**Skeleton only.** Implementation lands in M1 — see [docs/adr/0001](../../docs/adr/0001-record-architecture-decisions.md) and the architecture canvas §4.2.

## Responsibilities

- Aggregate search across MCP Registry and Skills Registry.
- OIDC login (`/api/v1/auth/oidc`) and short-lived install tokens.
- Publish workflow orchestration (calls `publish-pipeline` Argo workflows).
- Approval state machine.
- Subscriptions + sync feed for the CLI.
- Audit log emission to Loki.

## Tech stack (M1)

| Concern | Choice |
|---|---|
| Language | Go 1.23+ |
| HTTP framework | [`labstack/echo`](https://echo.labstack.com/) |
| DB driver | `pgx/v5` |
| Schema codegen | [`sqlc`](https://sqlc.dev) |
| Migrations | `golang-migrate` |
| OIDC | `coreos/go-oidc` |
| OpenAPI | generated from [`packages/proto/portal-api.openapi.yaml`](../../packages/proto/) |

## Endpoints (planned)

```
POST  /api/v1/auth/oidc                                # SSO callback
GET   /api/v1/packages                                 # search (kind=mcp|skill)
GET   /api/v1/packages/{ns}/{name}                     # detail
GET   /api/v1/packages/{ns}/{name}/versions/{ver}      # version metadata
POST  /api/v1/packages/{ns}/{name}/versions            # publish draft (multipart)
POST  /api/v1/approvals/{id}/decide                    # approval action
GET   /api/v1/me/subscriptions                         # CLI sync feed
PUT   /api/v1/me/subscriptions                         # subscribe / unsubscribe
POST  /api/v1/install-tokens                           # short-lived download token
```

See the live API table in the architecture canvas §4.2.

## Layout (M1 target)

```
portal-api/
├── BUILD.bazel
├── cmd/portal-api/main.go
├── internal/
│   ├── api/         # echo handlers, request/response types
│   ├── auth/        # OIDC, JWT, RBAC
│   ├── store/       # sqlc-generated DB layer
│   ├── search/      # facade over registries
│   ├── publish/     # Argo client
│   └── audit/       # Loki emitter
├── db/
│   ├── migrations/
│   └── queries/     # .sql files for sqlc
└── README.md
```

## Local development (M1)

```bash
bazel run //services/portal-api:portal-api -- --config=deploy/local/portal-api.yaml
```

Requires `deploy/local/docker-compose.yml` to be running (Postgres + MinIO).
