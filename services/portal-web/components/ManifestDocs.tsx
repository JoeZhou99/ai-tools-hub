// Server component that renders the human-facing fields of an MCP/Skill
// manifest: usage (when_to_use, example_prompts), packageArguments,
// environmentVariables, and security. These are written by hand at publish
// time and the catalog UI is the only place they're read — so silent failures
// (renderer doesn't know about a field) cost almost nothing, but a careless
// `string` rendering of an object would crash the page.
//
// Every accessor below is defensive: shape mismatches degrade to "skip the
// section" rather than throwing.

import { Card, MutedText, Pill, SectionLabel } from "@/components/ui";

interface Labels {
  whenToUseEyebrow: string;
  examplePromptsEyebrow: string;
  configEyebrow: string;
  configArgs: string;
  configEnv: string;
  configRequired: string;
  configSecret: string;
  securityEyebrow: string;
  securitySecrets: string;
  securityNetworkEgress: string;
  securitySideEffects: string;
}

interface DeclaredVar {
  name: string;
  description?: string;
  isRequired?: boolean;
  isSecret?: boolean;
  default?: string;
}

interface Usage {
  when_to_use?: string;
  example_prompts?: string[];
}

interface Security {
  secrets?: string;
  network_egress?: string;
  side_effects?: string;
}

function asUsage(raw: unknown): Usage {
  if (!raw || typeof raw !== "object") return {};
  const r = raw as Record<string, unknown>;
  const out: Usage = {};
  if (typeof r.when_to_use === "string") out.when_to_use = r.when_to_use;
  if (Array.isArray(r.example_prompts)) {
    out.example_prompts = r.example_prompts.filter((x): x is string => typeof x === "string");
  }
  return out;
}

function asSecurity(raw: unknown): Security {
  if (!raw || typeof raw !== "object") return {};
  const r = raw as Record<string, unknown>;
  const out: Security = {};
  for (const k of ["secrets", "network_egress", "side_effects"] as const) {
    if (typeof r[k] === "string") out[k] = r[k] as string;
  }
  return out;
}

function asDeclaredVars(raw: unknown): DeclaredVar[] {
  if (!Array.isArray(raw)) return [];
  return raw
    .filter((e): e is Record<string, unknown> => typeof e === "object" && e !== null)
    .map((e) => ({
      name: typeof e.name === "string" ? e.name : "",
      description: typeof e.description === "string" ? e.description : undefined,
      isRequired: typeof e.isRequired === "boolean" ? e.isRequired : undefined,
      isSecret: typeof e.isSecret === "boolean" ? e.isSecret : undefined,
      default: typeof e.default === "string" ? e.default : undefined,
    }))
    .filter((v) => v.name);
}

export function ManifestDocs({
  manifest,
  labels,
}: {
  manifest: Record<string, unknown>;
  labels: Labels;
}) {
  const usage = asUsage(manifest.usage);
  const security = asSecurity(manifest.security);
  // packageArguments / environmentVariables may live at top level (server.json
  // canonical) or nested under runtime — accept both.
  const rt = (manifest.runtime ?? {}) as Record<string, unknown>;
  const args = asDeclaredVars(manifest.packageArguments ?? rt.packageArguments);
  const envs = asDeclaredVars(manifest.environmentVariables ?? rt.environmentVariables);
  const hasUsage = Boolean(usage.when_to_use || (usage.example_prompts?.length ?? 0) > 0);
  const hasConfig = args.length > 0 || envs.length > 0;
  const hasSecurity = Boolean(security.secrets || security.network_egress || security.side_effects);
  if (!hasUsage && !hasConfig && !hasSecurity) return null;

  return (
    <>
      {usage.when_to_use && (
        <section className="mt-10">
          <SectionLabel>{labels.whenToUseEyebrow}</SectionLabel>
          <p
            className="mt-3 text-[color:var(--color-fg-secondary)]"
            style={{ fontSize: "14px", lineHeight: 1.6 }}
          >
            {usage.when_to_use}
          </p>
        </section>
      )}

      {usage.example_prompts && usage.example_prompts.length > 0 && (
        <section className="mt-8">
          <SectionLabel>{labels.examplePromptsEyebrow}</SectionLabel>
          <Card className="mt-3 divide-y divide-[color:var(--color-border-subtle)]">
            {usage.example_prompts.map((p) => (
              <div key={p} className="px-4 py-3">
                <code
                  className="text-mono text-[color:var(--color-fg-primary)]"
                  style={{ fontSize: "12px", lineHeight: 1.55 }}
                >
                  {p}
                </code>
              </div>
            ))}
          </Card>
        </section>
      )}

      {hasConfig && (
        <section className="mt-8">
          <SectionLabel>{labels.configEyebrow}</SectionLabel>
          <Card className="mt-3 divide-y divide-[color:var(--color-border-subtle)]">
            {args.length > 0 && <VarTable label={labels.configArgs} vars={args} labels={labels} />}
            {envs.length > 0 && <VarTable label={labels.configEnv} vars={envs} labels={labels} />}
          </Card>
        </section>
      )}

      {hasSecurity && (
        <section className="mt-8">
          <SectionLabel>{labels.securityEyebrow}</SectionLabel>
          <Card className="mt-3 divide-y divide-[color:var(--color-border-subtle)]">
            <SecurityRow label={labels.securitySecrets} value={security.secrets} />
            <SecurityRow label={labels.securityNetworkEgress} value={security.network_egress} />
            <SecurityRow label={labels.securitySideEffects} value={security.side_effects} />
          </Card>
        </section>
      )}
    </>
  );
}

function VarTable({
  label,
  vars,
  labels,
}: {
  label: string;
  vars: DeclaredVar[];
  labels: Labels;
}) {
  return (
    <div className="px-4 py-3">
      <MutedText
        className="uppercase"
        style={{ fontSize: "10px", fontWeight: 510, letterSpacing: "0.1em" } as React.CSSProperties}
      >
        {label}
      </MutedText>
      <ul className="mt-2 space-y-2">
        {vars.map((v) => (
          <li key={v.name} className="flex items-baseline gap-3 flex-wrap">
            <code
              className="text-mono text-[color:var(--color-fg-primary)]"
              style={{ fontSize: "12px" }}
            >
              {v.name}
            </code>
            {v.isRequired && <Pill>{labels.configRequired}</Pill>}
            {v.isSecret && <Pill tone="accent">{labels.configSecret}</Pill>}
            {v.description && (
              <span
                className="text-[color:var(--color-fg-secondary)]"
                style={{ fontSize: "12px", lineHeight: 1.5 }}
              >
                {v.description}
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

function SecurityRow({ label, value }: { label: string; value: string | undefined }) {
  if (!value) return null;
  return (
    <div className="px-4 py-3">
      <MutedText
        className="uppercase"
        style={{ fontSize: "10px", fontWeight: 510, letterSpacing: "0.1em" } as React.CSSProperties}
      >
        {label}
      </MutedText>
      <p
        className="mt-1 text-[color:var(--color-fg-secondary)]"
        style={{ fontSize: "13px", lineHeight: 1.6 }}
      >
        {value}
      </p>
    </div>
  );
}
