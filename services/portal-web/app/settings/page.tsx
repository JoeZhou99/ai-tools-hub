import { redirect } from "next/navigation";

import { AppShell } from "@/components/AppShell";
import { Card, SectionLabel } from "@/components/ui";
import { getSessionToken, isLoggedIn } from "@/lib/auth";
import { getMe, type Me } from "@/lib/api";
import { getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";

export const dynamic = "force-dynamic";

// Decode a JWT payload without verifying — verification happens server-side
// in portal-api on every authed call. We only need the `exp` claim here to
// show the user when their session will lapse.
function decodeJwtExp(token: string | null): Date | null {
  if (!token) return null;
  const parts = token.split(".");
  if (parts.length !== 3) return null;
  try {
    const payload = JSON.parse(
      Buffer.from(parts[1].replace(/-/g, "+").replace(/_/g, "/"), "base64").toString("utf8"),
    ) as { exp?: number };
    return payload.exp ? new Date(payload.exp * 1000) : null;
  } catch {
    return null;
  }
}

export default async function SettingsPage() {
  if (!(await isLoggedIn())) redirect("/login?next=/settings");
  const [dict, locale, theme, token] = await Promise.all([
    getDictionary(),
    getLocale(),
    getTheme(),
    getSessionToken(),
  ]);

  // /auth/me is the source of truth — the user_cookie may be stale across
  // a Feishu profile rename. Fall back to a partial Me on transient failure
  // so the page still renders the parts we know from the JWT.
  let me: Me | null = null;
  try {
    me = token ? await getMe(token) : null;
  } catch {
    me = null;
  }

  const tokenExpiresAt = decodeJwtExp(token);
  const t = dict.pages.settings;
  const fmt = new Intl.DateTimeFormat(locale === "zh-CN" ? "zh-CN" : "en-US", {
    dateStyle: "medium",
    timeStyle: "short",
  });

  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <SectionLabel>{t.eyebrow}</SectionLabel>
      <h1 className="text-h1 text-[color:var(--color-fg-primary)] mt-2">{t.title}</h1>
      <p className="text-body text-[color:var(--color-fg-muted)] mt-3">{t.intro}</p>

      <Card className="mt-6 max-w-2xl">
        <div className="px-6 py-4 border-b border-[color:var(--color-border-subtle)]">
          <SectionLabel>{t.accountSection}</SectionLabel>
        </div>
        <dl className="divide-y divide-[color:var(--color-border-subtle)]">
          <Row label={t.fieldDisplayName} value={me?.display_name ?? "—"} />
          <Row label={t.fieldEmail} value={me?.email ?? "—"} mono />
          <Row label={t.fieldUserID} value={me?.user_id ?? "—"} mono />
          <Row
            label={t.fieldFeishuOpenID}
            value={me?.feishu_open_id ?? t.fieldFeishuOpenIDMissing}
            mono={!!me?.feishu_open_id}
          />
          {me?.is_admin && <Row label={t.fieldRole} value={dict.topbar.adminBadge} />}
        </dl>
      </Card>

      <Card className="mt-6 max-w-2xl">
        <div className="px-6 py-4 border-b border-[color:var(--color-border-subtle)]">
          <SectionLabel>{t.sessionSection}</SectionLabel>
        </div>
        <dl className="divide-y divide-[color:var(--color-border-subtle)]">
          <Row
            label={t.fieldTokenExpires}
            value={tokenExpiresAt ? fmt.format(tokenExpiresAt) : "—"}
          />
          <Row
            label={t.fieldRefresh}
            value={me?.has_refresh ? t.refreshOn : t.refreshOff}
          />
        </dl>
        <div className="px-6 py-4 text-caption text-[color:var(--color-fg-subtle)]">
          {t.sessionHint}
        </div>
      </Card>
    </AppShell>
  );
}

function Row({
  label,
  value,
  mono = false,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div className="px-6 py-3 flex items-center justify-between gap-6">
      <dt className="text-small text-[color:var(--color-fg-muted)] shrink-0">{label}</dt>
      <dd
        className={`text-small text-[color:var(--color-fg-primary)] text-right ${mono ? "font-mono" : ""}`}
      >
        {value}
      </dd>
    </div>
  );
}
