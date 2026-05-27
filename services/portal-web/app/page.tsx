import { AppShell } from "@/components/AppShell";
import { Badge, Card, Code, Divider, MutedText, Pill, SectionLabel } from "@/components/ui";
import { type Package, listPackages } from "@/lib/api";
import { type Dictionary, getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";
import Link from "next/link";

export const dynamic = "force-dynamic";

interface SearchParams {
  q?: string;
  kind?: "mcp" | "skill";
}

export default async function CatalogPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const [params, dict, locale, theme] = await Promise.all([
    searchParams,
    getDictionary(),
    getLocale(),
    getTheme(),
  ]);
  const filter = params.kind;
  const q = params.q;

  let packages: Package[] = [];
  let apiError: string | null = null;
  try {
    packages = await listPackages({ kind: filter, q });
  } catch (e) {
    apiError = e instanceof Error ? e.message : "fetch failed";
  }

  const mcpCount = packages.filter((p) => p.kind === "mcp").length;
  const skillCount = packages.filter((p) => p.kind === "skill").length;

  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <Header dict={dict} q={q} />

      <div className="mt-8 flex items-center gap-2">
        <FilterPill href="/" active={!filter}>
          {dict.catalog.filterAll}
          <MutedText className="ml-1.5">{packages.length}</MutedText>
        </FilterPill>
        <FilterPill href="/?kind=mcp" active={filter === "mcp"}>
          {dict.catalog.filterMcp}
          <MutedText className="ml-1.5">{mcpCount}</MutedText>
        </FilterPill>
        <FilterPill href="/?kind=skill" active={filter === "skill"}>
          {dict.catalog.filterSkills}
          <MutedText className="ml-1.5">{skillCount}</MutedText>
        </FilterPill>
      </div>

      <Divider className="mt-6" />

      {apiError ? (
        <ApiErrorBanner dict={dict} message={apiError} />
      ) : packages.length === 0 ? (
        <EmptyState dict={dict} q={q} />
      ) : (
        <ul className="mt-6 grid gap-3">
          {packages.map((pkg) => (
            <li key={pkg.id}>
              <PackageRow pkg={pkg} dict={dict} />
            </li>
          ))}
        </ul>
      )}
    </AppShell>
  );
}

function Header({ dict, q }: { dict: Dictionary; q?: string }) {
  return (
    <div className="flex flex-col gap-3">
      <SectionLabel>{dict.catalog.eyebrow}</SectionLabel>
      <h1 className="text-h1 text-[color:var(--color-fg-primary)]">{dict.catalog.heading}</h1>
      <p className="text-body text-[color:var(--color-fg-muted)] max-w-2xl">
        {dict.catalog.subheading_part1}
        <Code>kai install</Code>
        {dict.catalog.subheading_part2}
      </p>
      <form action="/" method="get" className="mt-4 max-w-md">
        <input
          name="q"
          defaultValue={q ?? ""}
          placeholder={dict.catalog.searchPlaceholder}
          className="input"
          autoComplete="off"
        />
      </form>
    </div>
  );
}

function FilterPill({
  href,
  active,
  children,
}: {
  href: string;
  active: boolean;
  children: React.ReactNode;
}) {
  return (
    <Link
      href={href}
      className="pill cursor-pointer"
      style={
        active
          ? {
              borderColor: "rgba(113,112,255,0.45)",
              color: "var(--color-fg-primary)",
              background: "rgba(113,112,255,0.06)",
            }
          : undefined
      }
    >
      {children}
    </Link>
  );
}

function PackageRow({ pkg, dict }: { pkg: Package; dict: Dictionary }) {
  const ref = `${pkg.kind}/${pkg.namespace}/${pkg.name}`;
  return (
    <Link href={`/packages/${pkg.kind}/${pkg.namespace}/${pkg.name}`} className="block">
      <Card hover className="p-5 transition-colors">
        <div className="flex items-start justify-between gap-6">
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <Pill tone={pkg.kind === "mcp" ? "accent" : "neutral"}>
                {pkg.kind === "mcp" ? dict.kind.mcp : dict.kind.skill}
              </Pill>
              <span
                className="text-[color:var(--color-fg-primary)]"
                style={{ fontSize: "15px", fontWeight: 590, letterSpacing: "-0.165px" }}
              >
                {pkg.display_name || pkg.name}
              </span>
              <Code className="text-[11px]">{ref}</Code>
            </div>
            <p
              className="mt-2 text-[color:var(--color-fg-muted)]"
              style={{ fontSize: "13px", lineHeight: 1.55, letterSpacing: "-0.13px" }}
            >
              {pkg.description || dict.catalog.noDescription}
            </p>
            <div className="mt-3 flex items-center gap-3 flex-wrap">
              <MetaItem label={dict.catalog.metaNamespace} value={pkg.namespace} />
              <MetaDot />
              <MetaItem label={dict.catalog.metaVisibility} value={pkg.visibility} />
              {pkg.latest && (
                <>
                  <MetaDot />
                  <MetaItem label={dict.catalog.metaLatest} value={pkg.latest} mono />
                </>
              )}
              {pkg.tags && pkg.tags.length > 0 && (
                <>
                  <MetaDot />
                  <span className="flex items-center gap-1">
                    {pkg.tags.slice(0, 4).map((t) => (
                      <Badge key={t}>{t}</Badge>
                    ))}
                  </span>
                </>
              )}
            </div>
          </div>
          <div className="shrink-0 self-center">
            <ChevronRight />
          </div>
        </div>
      </Card>
    </Link>
  );
}

function MetaItem({
  label,
  value,
  mono = false,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <MutedText
        className="uppercase"
        style={
          { fontSize: "10px", fontWeight: 510, letterSpacing: "0.08em" } as React.CSSProperties
        }
      >
        {label}
      </MutedText>
      <span
        className={`text-[color:var(--color-fg-secondary)] ${mono ? "text-mono" : ""}`}
        style={{ fontSize: "12px", fontWeight: 510 }}
      >
        {value}
      </span>
    </span>
  );
}

function MetaDot() {
  return (
    <span
      className="inline-block w-[3px] h-[3px] rounded-full"
      style={{ background: "var(--color-fg-subtle)" }}
    />
  );
}

function ChevronRight() {
  return (
    <svg
      width="14"
      height="14"
      viewBox="0 0 14 14"
      fill="none"
      className="text-[color:var(--color-fg-subtle)]"
      aria-hidden="true"
    >
      <path
        d="M5 3l4 4-4 4"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function EmptyState({ dict, q }: { dict: Dictionary; q?: string }) {
  return (
    <Card className="mt-6 p-10 flex flex-col items-center text-center gap-3">
      <SectionLabel>{dict.catalog.emptyEyebrow}</SectionLabel>
      <h3 className="text-h3 text-[color:var(--color-fg-primary)]">
        {q ? dict.catalog.emptyTitleSearch : dict.catalog.emptyTitleFresh}
      </h3>
      <p className="text-small text-[color:var(--color-fg-muted)] max-w-md">
        {q ? (
          dict.catalog.emptySearchHint
        ) : (
          <>
            {dict.catalog.emptyFreshHint_part1}
            <Code>kai publish</Code>
            {dict.catalog.emptyFreshHint_part2}
          </>
        )}
      </p>
    </Card>
  );
}

function ApiErrorBanner({
  dict,
  message,
}: {
  dict: Dictionary;
  message: string;
}) {
  return (
    <Card className="mt-6 p-6 flex flex-col gap-2">
      <SectionLabel>{dict.catalog.apiErrorEyebrow}</SectionLabel>
      <p className="text-small text-[color:var(--color-fg-secondary)]">
        {dict.catalog.apiErrorIntro_part1}
        <Code>portal-api</Code>
        {dict.catalog.apiErrorIntro_part2}
        <Code>{process.env.PORTAL_API_URL ?? "http://localhost:8080"}</Code>
        {dict.catalog.apiErrorIntro_part3}
      </p>
      <p className="text-mono text-[color:var(--color-fg-subtle)] mt-1">{message}</p>
    </Card>
  );
}
