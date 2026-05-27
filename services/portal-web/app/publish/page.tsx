import { AppShell } from "@/components/AppShell";
import { Card, Code, Divider, MutedText, Pill, SectionLabel } from "@/components/ui";
import { type Package, listPackages } from "@/lib/api";
import { formatTime } from "@/lib/format";
import { type Dictionary, getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";
import Link from "next/link";

export const dynamic = "force-dynamic";

// How many "Recent packages" rows to render on the publish page. The page is
// CLI-first reference docs; the recent list is a glance, not a directory —
// for the full list users go to /catalog.
const RECENT_LIMIT = 10;

export default async function PublishPage() {
  const [dict, locale, theme] = await Promise.all([
    getDictionary(),
    getLocale(),
    getTheme(),
  ]);

  let packages: Package[] = [];
  let apiError: string | null = null;
  try {
    packages = await listPackages();
  } catch (e) {
    apiError = e instanceof Error ? e.message : "fetch failed";
  }

  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <SectionLabel>{dict.pages.publish.eyebrow}</SectionLabel>
      <h1 className="text-h1 text-[color:var(--color-fg-primary)] mt-2">
        {dict.pages.publish.title}
      </h1>
      <p className="text-body text-[color:var(--color-fg-muted)] max-w-2xl mt-3">
        {dict.pages.publish.intro}
      </p>

      <Divider className="mt-8" />

      {/* How to publish */}
      <section className="mt-8">
        <SectionLabel>{dict.pages.publish.howToEyebrow}</SectionLabel>
        <p className="text-small text-[color:var(--color-fg-secondary)] mt-3">
          {dict.pages.publish.howToDescription}
        </p>
        <div className="mt-4 grid gap-3 max-w-2xl">
          <Card className="p-4">
            <SectionLabel>{dict.pages.publish.mcpEyebrow}</SectionLabel>
            <Code className="mt-2 block">
              kai publish mcp/&lt;team&gt;/&lt;name&gt;@&lt;semver&gt; --manifest mcp.json
            </Code>
          </Card>
          <Card className="p-4">
            <SectionLabel>{dict.pages.publish.skillEyebrow}</SectionLabel>
            <Code className="mt-2 block">
              kai publish skill/&lt;team&gt;/&lt;name&gt;@&lt;semver&gt; --from-dir .
            </Code>
          </Card>
        </div>
      </section>

      <Divider className="mt-10" />

      {/* Approval workflow */}
      <section className="mt-8">
        <SectionLabel>{dict.pages.publish.approvalEyebrow}</SectionLabel>
        <p className="text-small text-[color:var(--color-fg-secondary)] mt-3 max-w-2xl">
          {dict.pages.publish.approvalDescription}
        </p>
        <Card className="mt-4 max-w-2xl overflow-hidden">
          <ol className="divide-y divide-[color:var(--color-border-subtle)]">
            <Step n={1}>{dict.pages.publish.approvalStep1}</Step>
            <Step n={2}>{dict.pages.publish.approvalStep2}</Step>
            <Step n={3}>{dict.pages.publish.approvalStep3}</Step>
            <Step n={4}>{dict.pages.publish.approvalStep4}</Step>
          </ol>
        </Card>
      </section>

      <Divider className="mt-10" />

      {/* Version management */}
      <section className="mt-8">
        <SectionLabel>{dict.pages.publish.yankEyebrow}</SectionLabel>
        <div className="mt-4 grid gap-3 max-w-2xl">
          <div>
            <p className="text-small text-[color:var(--color-fg-secondary)]">
              {dict.pages.publish.yankDescription}
            </p>
            <Code className="mt-2 block">
              kai yank mcp/&lt;team&gt;/&lt;name&gt;@&lt;semver&gt; --reason &quot;security patch pending&quot;
            </Code>
          </div>
          <div>
            <p className="text-small text-[color:var(--color-fg-secondary)]">
              {dict.pages.publish.unYankDescription}
            </p>
            <Code className="mt-2 block">kai unyank mcp/&lt;team&gt;/&lt;name&gt;@&lt;semver&gt;</Code>
          </div>
        </div>
      </section>

      <Divider className="mt-10" />

      {/* Recent packages */}
      <section className="mt-8">
        <SectionLabel>{dict.pages.publish.recentEyebrow}</SectionLabel>
        {apiError ? (
          <Card className="mt-4 p-6">
            <p className="text-small text-[color:var(--color-fg-muted)]">{apiError}</p>
          </Card>
        ) : packages.length === 0 ? (
          <Card className="mt-4 p-6">
            <p className="text-small text-[color:var(--color-fg-muted)]">
              {dict.pages.publish.recentEmpty}
            </p>
          </Card>
        ) : (
          <Card className="mt-4 overflow-hidden">
            <table className="w-full">
              <thead>
                <tr
                  className="text-[color:var(--color-fg-subtle)]"
                  style={{
                    fontSize: "10px",
                    fontWeight: 510,
                    letterSpacing: "0.1em",
                    textTransform: "uppercase",
                  }}
                >
                  <Th>{dict.pages.publish.colPackage}</Th>
                  <Th>{dict.pages.publish.colKind}</Th>
                  <Th>{dict.pages.publish.colLatest}</Th>
                  <Th>{dict.pages.publish.colUpdated}</Th>
                </tr>
              </thead>
              <tbody>
                {packages.slice(0, RECENT_LIMIT).map((pkg, i) => (
                  <PackageRow key={pkg.id} pkg={pkg} dict={dict} locale={locale} first={i === 0} />
                ))}
              </tbody>
            </table>
            {packages.length > RECENT_LIMIT && (
              <div className="px-4 py-3 border-t border-[color:var(--color-border-subtle)]">
                <Link
                  href="/"
                  className="text-small text-[color:var(--color-accent)] hover:underline"
                >
                  {dict.pages.publish.recentSeeAll}
                </Link>
              </div>
            )}
          </Card>
        )}
      </section>
    </AppShell>
  );
}

function Step({ n, children }: { n: number; children: React.ReactNode }) {
  return (
    <li className="flex items-center gap-4 px-4 py-3">
      <span
        className="shrink-0 w-6 h-6 rounded-full flex items-center justify-center text-[color:var(--color-fg-muted)]"
        style={{
          fontSize: "11px",
          fontWeight: 600,
          border: "1px solid var(--color-border-subtle)",
        }}
      >
        {n}
      </span>
      <span className="text-small text-[color:var(--color-fg-secondary)]">{children}</span>
    </li>
  );
}

function PackageRow({
  pkg,
  dict,
  locale,
  first,
}: {
  pkg: Package;
  dict: Dictionary;
  locale: import("@/lib/i18n-shared").Locale;
  first: boolean;
}) {
  const ref = `${pkg.kind}/${pkg.namespace}/${pkg.name}`;
  return (
    <tr className={first ? "" : "border-t border-[color:var(--color-border-subtle)]"}>
      <Td>
        <Link
          href={`/packages/${pkg.kind}/${pkg.namespace}/${pkg.name}`}
          className="text-[color:var(--color-fg-primary)] hover:text-[color:var(--color-accent)]"
          style={{ fontSize: "13px", fontWeight: 510 }}
        >
          {pkg.display_name || pkg.name}
        </Link>
        <div className="mt-0.5">
          <Code className="text-[11px]">{ref}</Code>
        </div>
      </Td>
      <Td>
        <Pill tone={pkg.kind === "mcp" ? "accent" : "neutral"}>
          {pkg.kind === "mcp" ? dict.kind.mcp : dict.kind.skill}
        </Pill>
      </Td>
      <Td>
        {pkg.latest ? <Code className="text-[12px]">v{pkg.latest}</Code> : <MutedText>—</MutedText>}
      </Td>
      <Td className="text-[color:var(--color-fg-muted)] text-mono">
        {formatTime(pkg.updated_at, locale)}
      </Td>
    </tr>
  );
}

function Th({ children }: { children: React.ReactNode }) {
  return <th className="px-4 py-2.5 text-left">{children}</th>;
}

function Td({
  children,
  className = "",
}: {
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <td className={`px-4 py-3 align-middle ${className}`} style={{ fontSize: "13px" }}>
      {children}
    </td>
  );
}
