-- 0003: Security supply-chain fields on versions.
--
-- signature: cosign/sigstore signature of the artifact.
-- sbom_url:  URL of the SBOM (e.g. CycloneDX JSON in the object store).
-- scan_result: structured output from a vulnerability scanner.

ALTER TABLE versions ADD COLUMN IF NOT EXISTS signature TEXT;
ALTER TABLE versions ADD COLUMN IF NOT EXISTS sbom_url TEXT;
ALTER TABLE versions ADD COLUMN IF NOT EXISTS scan_result JSONB;
