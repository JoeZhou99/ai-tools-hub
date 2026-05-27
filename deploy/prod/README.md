# deploy/prod

Production Kubernetes manifests for **ai-tools-hub**. One namespace, one
ingress host, four service Deployments, two stateful pieces (Postgres +
MinIO) backed by PVCs so data survives pod restarts and image upgrades.

```
00-namespace.yaml          aihub namespace
01-configmap.yaml          non-secret env (PORTAL_WEB_URL, AUTH_MODE, …)
02-secret.example.yaml     secret template — DO NOT commit real values
10-postgres.yaml           StatefulSet + PVC + headless Service
20-minio.yaml              StatefulSet + PVC + Service (api + console)
30-portal-api.yaml         Go BFF
31-portal-web.yaml         Next.js front-end
32-mcp-registry.yaml       MCP Registry v0.1 spec service
33-skills-registry.yaml    Agent Skills compat service
40-ingress.yaml            single host, path-based routing
```

## First-time deploy

1. **Create the cluster secret** (out-of-band — do NOT use the example file):

   ```bash
   kubectl -n aihub create secret generic aihub-secrets \
     --from-literal=POSTGRES_PASSWORD="$(openssl rand -hex 16)" \
     --from-literal=SESSION_SECRET="$(openssl rand -hex 32)" \
     --from-literal=MINIO_ROOT_USER='aihub-admin' \
     --from-literal=MINIO_ROOT_PASSWORD="$(openssl rand -hex 16)" \
     --from-literal=MINIO_ACCESS_KEY='aihub-admin' \
     --from-literal=MINIO_SECRET_KEY="$(openssl rand -hex 16)" \
     --from-literal=FEISHU_APP_ID='cli_xxxxxxxxxxxxxxxxx' \
     --from-literal=FEISHU_APP_SECRET='<from-open.feishu.cn>' \
     --from-literal=FEISHU_VERIFICATION_TOKEN='<from-open.feishu.cn>' \
     --from-literal=FEISHU_APPROVAL_CODE='<approval-definition-code>'
   ```

   `MINIO_ACCESS_KEY` and `MINIO_SECRET_KEY` should mirror the
   root creds — portal-api and skills-registry use those names. Two pairs
   exist so we can rotate the bucket service-account separately later
   without rotating root.

2. **Apply manifests** (the numeric prefix orders them):

   ```bash
   kubectl apply -f deploy/prod/
   ```

   Order matters: namespace first, then config + the secret you created
   above, then storage (postgres / minio), then services, then ingress.
   The filename prefixes encode that order, so a plain `apply -f` is fine.

3. **Wait for the data layer**:

   ```bash
   kubectl -n aihub rollout status statefulset/postgres
   kubectl -n aihub rollout status statefulset/minio
   ```

4. **First image push**. `:latest` is just a placeholder — the real image
   ref lands when GitLab CI runs. Until then `aihub-portal-api` /
   `aihub-portal-web` / etc. will be in `ImagePullBackOff`. Trigger a
   pipeline on the `dev` branch (or push to `master` for test env). The
   company build script (`/ksher_data/build_shell/build_front.sh`) will:

   - read `./Dockerfile` (the CI job copies `Dockerfile.<service>` to
     this path before invoking the script),
   - build + push the image as `<registry>/<SERVICE_NAME>:<tag>`,
   - run `kubectl set image deployment/$SERVICE_NAME $SERVICE_NAME=<img>`.

   `SERVICE_NAME` matches both the Deployment name and the container name
   inside the pod template (e.g. `aihub-portal-api`), so the script
   doesn't need any extra mapping.

5. **DNS + TLS**. Point `kaihub.ksherpay.com` at the ingress controller's
   external IP / LB. cert-manager picks up the TLS block in
   `40-ingress.yaml` and issues a cert via the `letsencrypt-prod`
   ClusterIssuer. If you're not using cert-manager, drop the annotation
   and create the `aihub-tls` Secret manually with your cert + key.

## Re-deploying

The CI pipeline (`.gitlab-ci.yml` at repo root) handles routine deploys.
Each push to `dev` / `master`, and each manually-triggered `release/*` or
`hotfix/*` branch run, fires four jobs in parallel — one per service —
that each copy `Dockerfile.<service>` → `Dockerfile`, run
`build_front.sh`, and let it roll the matching Deployment.

Reapplying these manifests is only needed when:

- you change env vars (ConfigMap / Secret),
- you change resource requests / probes / replica counts,
- you add a new ingress path.

A plain `kubectl apply -f deploy/prod/` is idempotent for all of the
above; live pods get rolled with zero downtime (`maxUnavailable: 0`).

**Heads-up:** if you re-apply manifests *after* CI has run, the
`image:` field in the Deployment reverts to the bootstrap `:latest`
placeholder. To preserve the running image tag, either remove the
`image:` line from the manifest before apply, or use a kustomize patch.
In practice we apply the manifest changes (probes / env / replicas) via
`kubectl apply --prune --selector=...` patches that omit the image
field, then let the next CI run re-set the image.

## Data survives redeploys — proof

- **Postgres**: data lives in the PVC `pgdata-postgres-0` (10 GiB by
  default). Deleting the Pod, the StatefulSet, or even the whole
  Deployment manifest does NOT delete the PVC. Only `kubectl delete pvc
  pgdata-postgres-0` or deleting the namespace will.
- **MinIO**: same pattern, PVC `data-minio-0`, 50 GiB.

To verify after a roll-out:

```bash
kubectl -n aihub get pvc
# NAME                STATUS   VOLUME      CAPACITY   ...
# pgdata-postgres-0   Bound    pvc-...     20Gi       ...
# data-minio-0        Bound    pvc-...     50Gi       ...
```

## Backups (recommended before going live)

The manifests don't include a backup job — the policy depends on your
storage class and whether you have an internal S3/OSS bucket for archive.
A minimum-viable starting point:

```yaml
# CronJob that runs pg_dump → S3 nightly. Schedule, retention, and the
# target bucket are infra-team decisions; sketch only.
apiVersion: batch/v1
kind: CronJob
metadata:
  name: postgres-backup
  namespace: aihub
spec:
  schedule: "0 17 * * *"   # 01:00 Asia/Shanghai
  jobTemplate:
    spec:
      template:
        spec:
          restartPolicy: OnFailure
          containers:
            - name: pgdump
              image: postgres:16-alpine
              command:
                - sh
                - -c
                - |
                  pg_dump "$DATABASE_URL" \
                    | gzip \
                    | aws s3 cp - s3://your-backup-bucket/aihub/$(date +%F).sql.gz
              # ...creds via secret...
```

## Troubleshooting

- **Service stuck in Pending PVC**: the cluster's default StorageClass
  is missing or not `WaitForFirstConsumer`. Set `storageClassName`
  explicitly in `10-postgres.yaml` / `20-minio.yaml`.
- **portal-api can't reach postgres**: check `kubectl -n aihub exec
  deploy/portal-api -- nslookup postgres`. Headless services need
  StatefulSet pods labelled correctly.
- **Feishu OAuth `redirect_uri mismatch`**: the URI you registered on
  open.feishu.cn must match `FEISHU_REDIRECT_URI` in
  `01-configmap.yaml` exactly, including scheme and path.
- **Presigned URLs return 403 in the browser**: `MINIO_PUBLIC_ENDPOINT`
  doesn't match the URL MinIO signed against. With the ingress here,
  it should be `kaihub.ksherpay.com/storage` (no scheme; MinIO adds it).
