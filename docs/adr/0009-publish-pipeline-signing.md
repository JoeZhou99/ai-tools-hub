# ADR-0009: Publish pipeline — Sigstore signing, syft SBOMs, Argo gating

- **Status**: Proposed
- **Date**: 2026-05-11
- **Authors**: @ai-platform-bootstrap
- **Reviewers**: @security, @ai-platform-backend, @staff-engineers

## Context

`services/publish-pipeline/README.md` declares "Async publish pipeline: scan, sign, generate SBOM, gate behind approvals, then promote." Today it is README-only — the actual implementation is "portal-api stores the tarball in MinIO and marks the version `published`." Anyone who can authenticate as a publishing team can put unsigned, unscanned code in front of every engineer's IDE.

The splash page already tells users packages are "signed, governed, and synced". Calling that a hard claim is the load-bearing reason any enterprise security team would approve this platform at all. Three concrete properties have to be true at GA:

1. **Provenance** — every published artifact is signed; consumers can verify "this tarball was produced by the publish-pipeline for this ref, this version".
2. **Bill of materials** — every artifact has a machine-readable SBOM that lists its dependencies, enabling a future "is any published package affected by CVE-2026-NNNN?" query in finite time.
3. **Gate** — non-trivial changes pause for human approval before promotion. We already have Feishu approval integration (`services/portal-api/internal/feishu/`); the pipeline must hand off to it and resume on the response.

ADR-0003 already committed to forking `modelcontextprotocol/registry`. The pipeline is the orchestration *around* that registry — what happens between `kai publish` and the artifact appearing in `GET /v0.1/servers`.

## Decision

We will implement the publish-pipeline as **Argo Workflows** templates that drive a fixed five-stage flow per publish, using **Sigstore cosign** for signing and **anchore/syft** for SBOM generation. The pipeline is the only path by which an artifact moves from MinIO-staging to MinIO-published.

### Pipeline stages

```
Submit ──► Build ──► Scan ──► Sign + SBOM ──► Approve ──► Promote
            │           │           │             │           │
            └─reject──┐ └──reject─┐ └────────────►│           │
                     ▼            ▼               ▼           ▼
              workflow.failed     blocked    pending-approval published
```

Each stage is an Argo template with a defined input (the previous stage's output artifact + metadata) and output. Failures are terminal for the workflow run; the artifact remains in `staging/` until garbage-collected at 7 days.

### Per-stage decisions

1. **Submit.** `portal-api` writes the tarball to `s3://staging/<ref>/<version>/`, creates a `version` row in state `submitted`, and triggers an Argo workflow with the artifact URL.
2. **Build.** For MCPs that ship source: re-build deterministically inside a hermetic Bazel container, then compare the resulting hash to what the publisher uploaded. Mismatch → reject. For pre-built tarballs: pass through.
3. **Scan.** Run `trivy fs` on the unpacked tree (CVEs in declared deps) and a forbidden-string check (private API keys, internal hostnames). Severity ≥ HIGH blocks; LOW/MEDIUM is annotated and visible in the portal-web detail page.
4. **Sign + SBOM.** Sign with `cosign sign-blob --key cosign://internal-kms-publish-pipeline` (KMS-backed, not file-based — we never have a private key on disk). Generate SBOM with `syft <tarball> -o spdx-json`. Both artifacts (`tarball.sig`, `sbom.spdx.json`) are uploaded to `s3://published/<ref>/<version>/` alongside the tarball.
5. **Approve.** If the version's package has `requiresApproval: true` (set per-namespace by team admins), create a Feishu approval instance via the existing `services/portal-api/internal/feishu/` client. The workflow suspends on a manual-resume step until the Feishu webhook lands at `portal-api`, which calls Argo's `argo resume` API with approve/reject. Versions without `requiresApproval` skip this stage.
6. **Promote.** Atomically move the metadata record's `status: pending → published` and update the MCP registry's `latest` pointer if applicable.

### Verification — the consumer side

`kai install` gains a default-on signature verification step:

1. Fetch the tarball.
2. Fetch the sibling `.sig` and the public key from `https://aihub.internal/.well-known/cosign-publish-pipeline.pub`.
3. `cosign verify-blob`; fail closed if the signature doesn't validate.
4. `--insecure-skip-verify` flag exists but logs prominently and is forbidden in CI.

### Signing key management

- The signing key lives in the cluster KMS (cloud-provider-agnostic via the cosign KMS interface). The pipeline container has `kms:Sign` permission for exactly one key.
- The public key is published at a well-known HTTPS path served by portal-api, with a 24-hour cache-control. Rotating the key publishes a new public key alongside the old one for a deprecation window; old signatures remain verifiable until we explicitly retire them.
- We deliberately avoid keyless / Fulcio-OIDC signing for the v1 — the cert lifetime (10 min) complicates offline verification scenarios that some of our CI runners need.

### Why Argo

Three of our infrastructure constraints:

- The pipeline must survive portal-api restarts (signing a 100 MB tarball is not "synchronous").
- Each stage runs in a different container image (syft, cosign, trivy, our Go build harness).
- Approval gates can sit for hours waiting on humans.

These are exactly the constraints Argo Workflows is built for: per-step container images, durable workflow state in etcd, suspend/resume primitives for human approval.

## Alternatives considered

### Alternative A: Synchronous signing inside portal-api

- Pros: no new infrastructure; simplest mental model.
- Cons: signing a large tarball is slow; we'd block API workers for tens of seconds per publish. Approval gates would either timeout or require sticky long-polling. Scanner sidecars don't compose well with a Go HTTP server. No retry semantics for a half-failed sign.
- Why rejected: wrong tool for an async multi-stage workflow.

### Alternative B: GitHub Actions instead of Argo

- Pros: developers already understand it; mature ecosystem of actions.
- Cons: GitHub Actions wants the source to live in GitHub; our publish-source is the in-cluster registry, not a repo. The cross-cluster control loop (portal-api → GitHub → portal-api) introduces a third-party dependency in the critical path of every publish. We'd also be paying for compute that already exists in our K8s cluster.
- Why rejected: misaligned with our hosting model.

### Alternative C: Keyless Sigstore (cosign + Fulcio + OIDC)

- Pros: no key material to rotate; "modern" signing posture.
- Cons: requires Sigstore's public-good Fulcio + Rekor to be reachable from every consumer at verify time, OR running our own Fulcio. Cert lifetime of 10 minutes means offline-after-issuance scenarios degrade. Some of our CI fleet has no egress.
- Why rejected: KMS keys give us simpler offline verification with a familiar rotation story. We can migrate later as Sigstore matures and our network posture evolves.

### Alternative D: Notary v2 instead of cosign

- Pros: OCI-native; aligns with image-distribution registry patterns.
- Cons: we're signing tarballs, not OCI images. Notary v2's data model is a poor fit; bringing it in would mean reframing every artifact as an OCI artifact for very little gain.
- Why rejected: cosign signs blobs naturally; notary requires accommodation.

### Alternative E: Defer signing entirely; require approval for everything

- Pros: zero crypto code to write or operate.
- Cons: doesn't solve the actual problem. An approved-but-unsigned artifact still can't be verified post-fact — once published, you have no proof it wasn't modified in transit or storage. Approval is a workflow gate; signing is a property of the artifact itself.
- Why rejected: orthogonal concerns. We need both.

## Consequences

- **Positive**:
  - Splash claim ("signed, governed, and synced") becomes truthful at GA.
  - Forward-compatible with future supply-chain attestations (SLSA, in-toto layer over the same cosign signatures).
  - SBOMs enable a future `kai audit` that answers "is any of my installed packages affected by CVE-NNNN?" in milliseconds against a CVE feed.
  - Approval audit trail is the same one Feishu already records — no new compliance surface.
- **Negative / risk**:
  - **Argo is a new runtime dependency** for the deploy stack. Mitigated by running it in the same namespace as portal-api with a single-node controller for v1; we can scale out later.
  - **KMS lock-in.** Each cloud provider has a different KMS. Mitigated by using cosign's KMS interface, which abstracts the provider; switching is a config change.
  - **Approval-stage UX surface.** The Feishu integration today handles "approve a version"; the workflow's resume hook is new and needs careful testing. We will canary with one namespace before defaulting on.
  - **Build-determinism gate is the strictest stage.** Initial publishes will fail at "Build" because authors don't expect deterministic rebuilds. Mitigated by clear error messages pointing to a "deterministic build guide" doc; opt-out per package with an explicit `acceptsNonDeterministicBuild: true` flag plus extra reviewer.
- **Follow-ups required**:
  - `services/publish-pipeline/workflows/` — Argo template manifests.
  - `services/publish-pipeline/scanners/` — sidecar images for trivy, syft, cosign-wrapper.
  - portal-api changes: workflow trigger on submit, webhook for resume, well-known public-key endpoint.
  - `cli/kai/internal/cli/install.go` — signature verification.
  - Ops runbook: key rotation procedure, Fulcio migration evaluation (revisit in 6 months).
  - Status indicator on portal-web detail page: signature ✔ / SBOM ✔ / scan ✔ chips.

## References

- [ADR-0003](0003-mcp-registry-fork-strategy.md) — pipeline orchestrates around the forked registry.
- [Sigstore cosign](https://docs.sigstore.dev/cosign/overview/)
- [anchore/syft](https://github.com/anchore/syft)
- [Argo Workflows](https://argo-workflows.readthedocs.io/)
- `services/publish-pipeline/README.md` — current skeleton that this ADR fleshes out.
- `services/portal-api/internal/feishu/client.go` — existing approval integration we hook into stage 5.
