# deploy/helm

> Helm charts for deploying `ai-tools-hub` to Kubernetes.

## Status

**Skeleton only.** Charts land in M2 (Beta).

## Anticipated charts

| Chart | Deploys |
|---|---|
| `ai-tools-hub-platform` | portal-api + portal-web + mcp-registry + skills-registry + ingress + cert-manager hooks |
| `ai-tools-hub-data` | postgres-ha (CloudNativePG operator), MinIO, Verdaccio, Harbor |
| `ai-tools-hub-pipelines` | Argo Workflows controller + WorkflowTemplates |

## Layout (target)

```
helm/
├── ai-tools-hub-platform/
│   ├── Chart.yaml
│   ├── values.yaml
│   ├── values-staging.yaml
│   ├── values-prod.yaml
│   └── templates/
├── ai-tools-hub-data/
│   └── ...
├── ai-tools-hub-pipelines/
│   └── ...
└── README.md
```

Topology and resource sizing live in the architecture canvas §8.

## Why three charts?

- **Lifecycle separation.** Data services (Postgres, MinIO) upgrade on a different cadence than apps.
- **Failure-blast radius.** A bad app deploy shouldn't risk re-rolling stateful sets.
- **Operator ownership.** SRE owns `-data`, platform team owns `-platform`, both own `-pipelines`.

## Deployment process (target)

```bash
helm upgrade --install ai-tools-hub-data deploy/helm/ai-tools-hub-data \
  --namespace ai-data --create-namespace \
  --values deploy/helm/ai-tools-hub-data/values-prod.yaml

helm upgrade --install ai-tools-hub-platform deploy/helm/ai-tools-hub-platform \
  --namespace ai-platform --create-namespace \
  --values deploy/helm/ai-tools-hub-platform/values-prod.yaml
```

Eventually GitOps via Argo CD; we keep the imperative flow documented for break-glass.
