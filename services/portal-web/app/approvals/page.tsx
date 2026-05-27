import { AppShell } from "@/components/AppShell";
import { Card, Pill, SectionLabel } from "@/components/ui";
import { approvalRef, listApprovals } from "@/lib/api";
import { formatTime } from "@/lib/format";
import { getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";
import Link from "next/link";

export const dynamic = "force-dynamic";

const FILTERS = ["", "pending", "approved", "rejected"] as const;

export default async function ApprovalsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | undefined>>;
}) {
  const [dict, locale, sp, theme] = await Promise.all([
    getDictionary(),
    getLocale(),
    searchParams,
    getTheme(),
  ]);
  const d = dict.pages.approvals;
  const state = sp.state ?? "";

  let approvals: Awaited<ReturnType<typeof listApprovals>> = [];
  let apiError = "";
  try {
    approvals = await listApprovals(state || undefined);
  } catch (e) {
    apiError = e instanceof Error ? e.message : "Unknown error";
  }

  const filterLabel = (f: string) => {
    if (f === "pending") return d.filterPending;
    if (f === "approved") return d.filterApproved;
    if (f === "rejected") return d.filterRejected;
    return d.filterAll;
  };

  const stateTone = (s: string): "neutral" | "accent" | "success" => {
    if (s === "pending") return "accent";
    if (s === "approved") return "success";
    return "neutral";
  };

  // Translate state code → user-facing label. Filter labels are already
  // localised; the row Pill must follow suit to avoid a Chinese tab bar
  // sitting on top of "approved" / "rejected" tags.
  const stateLabel = (s: string): string => {
    if (s === "pending") return d.filterPending;
    if (s === "approved") return d.filterApproved;
    if (s === "rejected") return d.filterRejected;
    return s;
  };

  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <SectionLabel>{d.eyebrow}</SectionLabel>
      <h1 className="text-h1 text-[color:var(--color-fg-primary)] mt-2">{d.title}</h1>
      <p className="text-body text-[color:var(--color-fg-muted)] mt-3 mb-6">{d.intro}</p>

      {/* Filter pills */}
      <div className="flex gap-2 mb-6">
        {FILTERS.map((f) => (
          <Link
            key={f}
            href={f ? `/approvals?state=${f}` : "/approvals"}
            className={`pill cursor-pointer ${
              state === f
                ? "border-[color:var(--color-accent)]/40 text-[color:var(--color-accent-hover)]"
                : ""
            }`}
          >
            {filterLabel(f)}
          </Link>
        ))}
      </div>

      {apiError ? (
        <Card className="p-5">
          <p className="text-small text-[color:var(--color-fg-muted)]">{apiError}</p>
        </Card>
      ) : approvals.length === 0 ? (
        <Card className="p-8 text-center">
          <p className="text-body text-[color:var(--color-fg-primary)]">{d.emptyTitle}</p>
          <p className="text-small text-[color:var(--color-fg-muted)] mt-1">{d.emptyHint}</p>
        </Card>
      ) : (
        <Card className="overflow-hidden">
          <table className="w-full text-left">
            <thead>
              <tr
                className="border-b border-[color:var(--color-border-subtle)]"
                style={{ fontSize: "12px", fontWeight: 510 }}
              >
                <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">{d.colPackage}</th>
                <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">{d.colVersion}</th>
                <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">{d.colSubmitter}</th>
                <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">{d.colState}</th>
                <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">{d.colCreated}</th>
              </tr>
            </thead>
            <tbody>
              {approvals.map((a) => {
                const ref = approvalRef(a);
                return (
                  <tr
                    key={a.id}
                    className="border-b border-[color:var(--color-border-subtle)] last:border-b-0 hover:bg-[color:var(--color-overlay-faint)] transition-colors"
                  >
                    <td className="px-4 py-3">
                      <Link
                        href={`/packages/${ref.kind}/${ref.namespace}/${ref.name}`}
                        className="text-[color:var(--color-accent)] hover:underline"
                        style={{ fontSize: "13px", fontWeight: 510 }}
                      >
                        {`${ref.kind}/${ref.namespace}/${ref.name}`}
                      </Link>
                      {a.package_display_name && a.package_display_name !== ref.name && (
                        <div
                          className="mt-0.5 text-[color:var(--color-fg-muted)]"
                          style={{ fontSize: "12px" }}
                        >
                          {a.package_display_name}
                        </div>
                      )}
                    </td>
                    <td
                      className="px-4 py-3 text-[color:var(--color-fg-secondary)]"
                      style={{ fontSize: "13px", fontFamily: "var(--font-mono)" }}
                    >
                      {ref.semver}
                    </td>
                    <td
                      className="px-4 py-3 text-[color:var(--color-fg-muted)]"
                      style={{ fontSize: "13px" }}
                    >
                      {a.published_by_email || "—"}
                    </td>
                    <td className="px-4 py-3">
                      <Pill tone={stateTone(a.state)}>{stateLabel(a.state)}</Pill>
                    </td>
                    <td
                      className="px-4 py-3 text-[color:var(--color-fg-muted)]"
                      style={{ fontSize: "13px" }}
                    >
                      {formatTime(a.created_at, locale)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </Card>
      )}
    </AppShell>
  );
}
