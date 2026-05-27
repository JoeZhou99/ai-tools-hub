# deploy/local

> Local-development docker-compose stack: Postgres, MinIO, and (eventually) running services.

## Status

The compose file in this directory is a **non-runnable example** (`docker-compose.yml.example`). M1 task `m1-local-compose` will turn it into a real, runnable file once portal-api and mcp-registry exist.

## Files

| File | Status |
|---|---|
| `docker-compose.yml.example` | Reference config (see comments inside) |
| `docker-compose.yml` | M1 — runnable, copy from `.example` and adjust |
| `seed/` | M1 — SQL seed data + sample MCP package |
| `secrets.env.example` | M1 — required env vars (gitignored real version) |

## Goals

```bash
cd deploy/local
cp docker-compose.yml.example docker-compose.yml
cp secrets.env.example secrets.env
docker compose up -d
```

After that, `kai` should be able to talk to `http://localhost:8080` (portal-api) and run the M1 e2e flow against it.

## Service map (target)

| Service | Port | Purpose |
|---|---|---|
| postgres | 5432 | Metadata for portal-api, mcp-registry |
| minio | 9000 / 9001 | Skill tarballs |
| portal-api | 8080 | API |
| mcp-registry | 8081 | v0.1 API |
| skills-registry | 8082 | Skills API |

## Why docker-compose, not Kind / Minikube locally?

- Lower friction for engineers without K8s experience.
- Faster iteration loop (no image push to local registry).
- The full K8s topology lives in Helm; local mirrors the *runtime* behavior, not the *deployment* topology.
