# publish-pipeline

> Async publish pipeline: scan, sign, generate SBOM, gate behind approvals, then promote.

## Status

**Skeleton only.** Implementation lands in M3 (GA milestone).

## Architecture

This is **not a long-running service** — it is a collection of [Argo Workflows](https://argo-workflows.readthedocs.io/) templates plus a small set of scanner sidecar images. `portal-api` triggers a workflow on every publish; the workflow drives the gates.

```mermaid
graph LR
    Submit[Submit] --> Build[Build]
    Build --> Scan[Scan]
    Scan --> Sign[Sign + SBOM]
    Sign --> Approve[Approve]
    Approve --> Promote[Promote]
```

(See architecture canvas §7.)

## Stages

| Stage | Tool | Outputs |
|---|---|---|
| Build | `npm pack` / `docker build` / `pip wheel` | Artifact in staging registry |
| Scan | Trivy + Semgrep + `npm audit` / `pip-audit` + custom MCP-tool analyzer | Findings JSON |
| Sign | [cosign](https://github.com/sigstore/cosign) + [syft](https://github.com/anchore/syft) | Signature + SBOM (CycloneDX) |
| Approve | Manual review or auto-approve based on risk tier | Approval record in DB |
| Promote | Move artifact from staging to production registry | New `version` row published |

## Risk tiers (gate decisions)

- **low** (internal team, no network egress) → auto-approve.
- **medium** (cross-team, contains LLM-prompt-facing tools) → maintainer single-sign.
- **high** (third-party origin, network egress, shell exec) → platform + security dual-sign.

(See architecture canvas §7 callouts.)

## Layout (target)

```
publish-pipeline/
├── BUILD.bazel
├── workflows/
│   ├── publish-mcp.yaml         # Argo WorkflowTemplate
│   ├── publish-skill.yaml
│   └── yank.yaml
├── scanners/
│   ├── mcp-tool-analyzer/       # Custom: parses MCP tool list, classifies
│   ├── prompt-injection/        # Custom: keyword + LLM judge
│   └── BUILD.bazel
└── README.md
```

## Why Argo Workflows?

- Already standard in K8s shops.
- Steps map cleanly to containerized scanners.
- Free retries, logs, UI for free.
- DAG semantics fit our pipeline naturally.

If we change our minds, the alternative is [Tekton](https://tekton.dev/) — captured here in case we revisit.
