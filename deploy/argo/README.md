# deploy/argo

> Argo Workflows templates for the publish pipeline.

## Status

**Skeleton only.** Templates land in M3.

## Layout (target)

```
argo/
├── workflowtemplates/
│   ├── publish-mcp.yaml          # Build → scan → sign → SBOM → approve → promote
│   ├── publish-skill.yaml        # Lint SKILL.md → scan → sign → approve → promote
│   ├── yank.yaml                 # Mark version yanked, propagate
│   └── nightly-rescan.yaml       # Re-scan all published versions weekly
├── eventbus/
│   └── default.yaml              # Optional Argo EventBus for async triggers
└── README.md
```

## Why Argo Workflows?

See [services/publish-pipeline/README.md](../../services/publish-pipeline/README.md) and the architecture canvas §7.

## Promotion flow

```
[Submit] -> [Build] -> [Scan] -> [Sign + SBOM] -> [Approve] -> [Promote]
```

Each stage is a separate template that can be invoked or retried independently. The full publish is a `WorkflowTemplate` that DAG-composes them.

## Local testing (M3 onward)

```bash
argo submit --watch deploy/argo/workflowtemplates/publish-mcp.yaml \
  --parameter package=mcp/team-pay/db-tool \
  --parameter version=1.0.0
```
