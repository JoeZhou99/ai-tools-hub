# deploy/terraform

> Infrastructure-as-Code for the underlying cloud / on-prem resources that K8s sits on top of.

## Status

**Skeleton only.** Modules land per environment when GA approaches.

## Scope

Terraform manages:

- Object storage (S3-compatible buckets for MinIO offload, or direct cloud storage if applicable).
- DNS records (`registry.ai-tools-hub.internal`, `portal.ai-tools-hub.internal`).
- IAM roles / service accounts / secrets backends.
- Optional: managed Postgres instance if we choose RDS/CloudSQL over CloudNativePG operator.
- Optional: TLS certs via cert-manager Cluster Issuer + Vault PKI.

Terraform does **not** manage:

- K8s workloads (those live in Helm).
- Application config (env-specific values files in Helm).

## Layout (target)

```
terraform/
├── modules/
│   ├── s3-storage/
│   ├── dns/
│   ├── iam/
│   └── postgres-managed/      # optional, if not using operator
├── envs/
│   ├── staging/
│   │   ├── main.tf
│   │   ├── variables.tf
│   │   └── backend.tf
│   └── prod/
│       └── ...
└── README.md
```

## State

Remote state in encrypted bucket; locking via DynamoDB / equivalent. Each env has an isolated state file. Never commit `.tfstate` files.

## Conventions

- All module inputs documented with `description = "..."` and validated with `validation` blocks.
- Outputs include only what other modules need; sensitive outputs marked `sensitive = true`.
- `terraform fmt` + `tflint` enforced in CI.
