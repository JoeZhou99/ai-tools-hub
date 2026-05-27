import { AppShell } from "@/components/AppShell";
import { CopyInstallButton } from "@/components/CopyInstallButton";
import { IDESnippets } from "@/components/IDESnippets";
import { ManifestDocs } from "@/components/ManifestDocs";
import { SubscribeButton } from "@/components/SubscribeButton";
import { Badge, Card, Code, Divider, MutedText, Pill, SectionLabel } from "@/components/ui";
import {
  type PackageDetail,
  type Version,
  getPackage,
  listTeams,
  listVersions,
} from "@/lib/api";
import { isLoggedIn } from "@/lib/auth";
import { formatTime } from "@/lib/format";
import { type Dictionary, getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";
import Link from "next/link";
import { notFound } from "next/navigation";

export const dynamic = "force-dynamic";

interface Params {
  kind: "mcp" | "skill";
  ns: string;
  name: string;
}

export default async function PackageDetailPage({
  params,
}: {
  params: Promise<Params>;
}) {
  const { kind, ns, name } = await params;
  if (kind !== "mcp" && kind !== "skill") notFound();

  const [dict, locale, theme, loggedIn] = await Promise.all([
    getDictionary(),
    getLocale(),
    getTheme(),
    isLoggedIn(),
  ]);

  let pkg: PackageDetail;
  let versions: Version[];
  try {
    [pkg, versions] = await Promise.all([getPackage(kind, ns, name), listVersions(kind, ns, name)]);
  } catch {
    notFound();
  }
  // Best-effort team lookup so the metadata row shows "AI Platform" rather
  // than the internal team id "t_platform". A failed listTeams returns []
  // and we fall back to the raw id below.
  const teams = await listTeams();
  const ownerTeamLabel =
    teams.find((t) => t.id === pkg.owner_team)?.display_name ?? pkg.owner_team;

  const latest = versions.find((v) => v.status === "published") ?? versions[0];
  const installCmd = `kai install ${kind}/${ns}/${name}${latest ? `@${latest.semver}` : ""}`;

  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <Breadcrumbs dict={dict} kind={kind} ns={ns} name={name} />

      <div className="mt-3 flex items-start justify-between gap-6 flex-wrap">
        <div className="flex flex-col gap-2.5 max-w-2xl">
          <div className="flex items-center gap-2 flex-wrap">
            <Pill tone={kind === "mcp" ? "accent" : "neutral"}>
              {kind === "mcp" ? dict.kind.mcp : dict.kind.skill}
            </Pill>
            <Code>
              {kind}/{ns}/{name}
            </Code>
            {latest?.semver && <Badge>v{latest.semver}</Badge>}
          </div>
          <h1
            className="text-[color:var(--color-fg-primary)]"
            style={{
              fontSize: "32px",
              lineHeight: 1.13,
              letterSpacing: "-0.704px",
              fontWeight: 510,
            }}
          >
            {pkg.display_name || pkg.name}
          </h1>
          <p
            className="text-[color:var(--color-fg-secondary)]"
            style={{
              fontSize: "16px",
              lineHeight: 1.6,
              letterSpacing: "-0.165px",
            }}
          >
            {pkg.description || dict.detail.notFoundDescription}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <CopyInstallButton
            packageRef={`${pkg.kind}/${pkg.namespace}/${pkg.name}`}
            semver={pkg.latest ?? ""}
            label={dict.detail.copyInstall}
            copiedLabel={dict.detail.snippetsCopied}
          />
          <SubscribeButton
            pkg={{ kind: pkg.kind, namespace: pkg.namespace, name: pkg.name }}
            loggedIn={loggedIn}
            labels={{
              subscribe: dict.detail.subscribe,
              subscribed: dict.detail.subscribed,
              subscribing: dict.detail.subscribing,
              unsubscribe: dict.detail.unsubscribe,
              loginToSubscribe: dict.detail.loginToSubscribe,
            }}
          />
        </div>
      </div>

      <Divider className="mt-8" />

      <section id="install" className="mt-8">
        <SectionLabel>{dict.detail.installEyebrow}</SectionLabel>
        <Card className="mt-3 p-4 flex items-center justify-between gap-4">
          <code
            className="text-mono text-[color:var(--color-fg-primary)]"
            style={{ fontSize: "13px" }}
          >
            $ {installCmd}
          </code>
          <Pill>{dict.detail.installShellTag}</Pill>
        </Card>
        <p className="mt-3 text-small text-[color:var(--color-fg-muted)]">
          {dict.detail.installAside_part1}
          <Code>kai sync</Code>
          {dict.detail.installAside_part2}
        </p>
      </section>

      {kind === "mcp" && latest && (
        <IDESnippets
          manifest={latest.manifest}
          fallbackName={name}
          labels={{
            eyebrow: dict.detail.snippetsEyebrow,
            intro: dict.detail.snippetsIntro,
            copy: dict.detail.snippetsCopy,
            copied: dict.detail.snippetsCopied,
            notMcp: dict.detail.snippetsNotMcp,
          }}
        />
      )}

      {latest && (
        <ManifestDocs
          manifest={latest.manifest}
          labels={{
            whenToUseEyebrow: dict.detail.whenToUseEyebrow,
            examplePromptsEyebrow: dict.detail.examplePromptsEyebrow,
            configEyebrow: dict.detail.configEyebrow,
            configArgs: dict.detail.configArgs,
            configEnv: dict.detail.configEnv,
            configRequired: dict.detail.configRequired,
            configSecret: dict.detail.configSecret,
            securityEyebrow: dict.detail.securityEyebrow,
            securitySecrets: dict.detail.securitySecrets,
            securityNetworkEgress: dict.detail.securityNetworkEgress,
            securitySideEffects: dict.detail.securitySideEffects,
          }}
        />
      )}

      <section className="mt-10">
        <SectionLabel>{dict.detail.metadataEyebrow}</SectionLabel>
        <Card className="mt-3">
          <dl className="divide-y divide-[color:var(--color-border-subtle)]">
            <Row label={dict.detail.rowOwnerTeam} value={ownerTeamLabel} />
            <Row label={dict.detail.rowVisibility} value={pkg.visibility} />
            <Row label={dict.detail.rowNamespace} value={pkg.namespace} />
            <Row label={dict.detail.rowLastUpdated} value={formatTime(pkg.updated_at, locale)} />
            {pkg.install_count_30d !== undefined && (
              <Row label={dict.detail.rowInstalls} value={pkg.install_count_30d.toLocaleString()} />
            )}
            {pkg.tags && pkg.tags.length > 0 && (
              <Row
                label={dict.detail.rowTags}
                value={
                  <span className="flex items-center gap-1.5 flex-wrap">
                    {pkg.tags.map((t) => (
                      <Badge key={t}>{t}</Badge>
                    ))}
                  </span>
                }
              />
            )}
          </dl>
        </Card>
      </section>

      <section className="mt-10">
        <div className="flex items-baseline justify-between">
          <SectionLabel>{dict.detail.versionsEyebrow}</SectionLabel>
          <MutedText className="text-caption">
            {dict.detail.versionsTotal(versions.length)}
          </MutedText>
        </div>
        <Card className="mt-3 overflow-hidden">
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
                <Th>{dict.detail.colVersion}</Th>
                <Th>{dict.detail.colStatus}</Th>
                <Th>{dict.detail.colPublished}</Th>
                <Th>{dict.detail.colPublisher}</Th>
                <Th>{dict.detail.colArtifactSha}</Th>
              </tr>
            </thead>
            <tbody>
              {versions.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-6">
                    <MutedText>{dict.detail.versionsEmpty}</MutedText>
                  </td>
                </tr>
              ) : (
                versions.map((v, i) => {
                  // Same SHA as the immediately-older version means this
                  // release shipped no artifact change — only metadata.
                  // Worth flagging because identical SHAs across 3+ rows
                  // make users wonder "did the bump actually take?".
                  const olderSha = versions[i + 1]?.artifact_sha;
                  const sameAsPrev =
                    !!v.artifact_sha && !!olderSha && v.artifact_sha === olderSha;
                  const publisherLabel =
                    v.published_by_name || v.published_by_email || "—";
                  return (
                    <tr
                      key={v.id}
                      className={i === 0 ? "" : "border-t border-[color:var(--color-border-subtle)]"}
                    >
                      <Td>
                        <Code className="text-[12px]">v{v.semver}</Code>
                      </Td>
                      <Td>
                        <StatusPill dict={dict} status={v.status} />
                      </Td>
                      <Td className="text-[color:var(--color-fg-muted)] text-mono">
                        {v.published_at ? formatTime(v.published_at, locale) : "—"}
                      </Td>
                      <Td>
                        {v.published_by_feishu_open_id ? (
                          // applink:// is Lark/Feishu's app-deeplink scheme.
                          // On a machine with Feishu installed this opens a
                          // 1-on-1 chat with the publisher; on a fresh
                          // browser it does nothing visible. We don't
                          // detect — failure mode is "the click does
                          // nothing", which is acceptable for a soft
                          // affordance.
                          <a
                            href={`applink://open-im?openId=${encodeURIComponent(v.published_by_feishu_open_id)}`}
                            className="text-[color:var(--color-accent)] hover:underline"
                            style={{ fontSize: "13px" }}
                          >
                            {publisherLabel}
                          </a>
                        ) : (
                          <span
                            className="text-[color:var(--color-fg-muted)]"
                            style={{ fontSize: "13px" }}
                          >
                            {publisherLabel}
                          </span>
                        )}
                      </Td>
                      <Td className="text-[color:var(--color-fg-subtle)] text-mono">
                        {v.artifact_sha ? `${v.artifact_sha.slice(0, 12)}…` : "—"}
                        {sameAsPrev && (
                          <MutedText
                            className="ml-2"
                            style={{ fontSize: "11px" } as React.CSSProperties}
                          >
                            {dict.detail.sameShaHint}
                          </MutedText>
                        )}
                      </Td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </Card>
      </section>
    </AppShell>
  );
}

function Breadcrumbs({
  dict,
  kind,
  ns,
  name,
}: {
  dict: Dictionary;
  kind: string;
  ns: string;
  name: string;
}) {
  return (
    <nav
      className="flex items-center gap-1.5 text-[color:var(--color-fg-muted)]"
      style={{ fontSize: "12px", fontWeight: 510 }}
    >
      <Link href="/" className="hover:text-[color:var(--color-fg-primary)]">
        {dict.detail.breadcrumbCatalog}
      </Link>
      <Sep />
      <Link href={`/?kind=${kind}`} className="hover:text-[color:var(--color-fg-primary)]">
        {kind}
      </Link>
      <Sep />
      <span className="text-[color:var(--color-fg-secondary)]">{ns}</span>
      <Sep />
      <span className="text-[color:var(--color-fg-primary)]">{name}</span>
    </nav>
  );
}

function Sep() {
  return <span className="text-[color:var(--color-fg-subtle)]">/</span>;
}

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between px-4 py-3">
      <MutedText
        className="uppercase"
        style={{ fontSize: "10px", fontWeight: 510, letterSpacing: "0.1em" } as React.CSSProperties}
      >
        {label}
      </MutedText>
      <span
        className="text-[color:var(--color-fg-secondary)]"
        style={{ fontSize: "13px", fontWeight: 510 }}
      >
        {value}
      </span>
    </div>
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

function StatusPill({
  dict,
  status,
}: {
  dict: Dictionary;
  status: Version["status"];
}) {
  const tone = status === "published" ? "success" : "neutral";
  const label =
    status === "published"
      ? dict.detail.statusPublished
      : status === "yanked"
        ? dict.detail.statusYanked
        : status === "draft"
          ? dict.detail.statusDraft
          : status === "pending"
            ? dict.detail.statusPending
            : status === "approved"
              ? dict.detail.statusApproved
              : status;
  return (
    <Pill tone={tone}>
      <span
        className="inline-block w-1.5 h-1.5 rounded-full"
        style={{
          background:
            status === "published"
              ? "var(--color-status-success)"
              : status === "yanked"
                ? "var(--color-fg-subtle)"
                : "var(--color-fg-muted)",
        }}
      />
      {label}
    </Pill>
  );
}
