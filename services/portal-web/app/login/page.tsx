import { redirect } from "next/navigation";

import { AppShell } from "@/components/AppShell";
import { FeishuSignInButton } from "@/components/FeishuSignInButton";
import { LoginForm } from "@/components/LoginForm";
import { Card, SectionLabel } from "@/components/ui";
import { isLoggedIn } from "@/lib/auth";
import { getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";

export const dynamic = "force-dynamic";

// Fetch the backend's advertised login mechanisms. When Feishu is wired
// we hide the dev-mode email form entirely (server-side gate still applies
// regardless — this is just to avoid showing UI that wouldn't work).
async function fetchAuthConfig(): Promise<{
  feishu_enabled: boolean;
  dev_mode: boolean;
}> {
  try {
    const base = process.env.PORTAL_API_URL ?? "http://localhost:8080";
    const res = await fetch(`${base}/api/v1/auth/config`, { cache: "no-store" });
    if (!res.ok) throw new Error("auth/config http " + res.status);
    return await res.json();
  } catch {
    // Fall back to "Feishu off" so contributors running portal-web alone
    // can still use the dev form to mint a token.
    return { feishu_enabled: false, dev_mode: true };
  }
}

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  // Already signed in? Skip the login page entirely. Honour the ?next= hint
  // so deep-link flows (middleware-driven redirects) land back on the
  // original page instead of dumping the user on the catalog every time.
  if (await isLoggedIn()) {
    const { next } = await searchParams;
    redirect(safeNext(next));
  }

  const [dict, locale, theme, cfg] = await Promise.all([
    getDictionary(),
    getLocale(),
    getTheme(),
    fetchAuthConfig(),
  ]);
  // The dev-mode email form is the only thing that justifies the "enter
  // your corporate email" copy. When Feishu is the only sign-in method the
  // intro line lies; swap it for a method-accurate prompt.
  const intro =
    cfg.dev_mode && !cfg.feishu_enabled
      ? dict.pages.login.introDevEmail
      : dict.pages.login.introFeishu;
  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <div className="max-w-md">
        <SectionLabel>{dict.pages.login.eyebrow}</SectionLabel>
        <h1 className="text-h1 text-[color:var(--color-fg-primary)] mt-2">
          {dict.pages.login.title}
        </h1>
        <p className="text-body text-[color:var(--color-fg-muted)] mt-3">{intro}</p>
        <Card className="mt-6 p-5 flex flex-col gap-5">
          {cfg.feishu_enabled && <FeishuSignInButton label={dict.pages.login.feishuButton} />}
          {cfg.feishu_enabled && cfg.dev_mode && (
            <div
              className="flex items-center gap-3 text-caption text-[color:var(--color-fg-subtle)]"
              aria-hidden="true"
            >
              <span className="flex-1 h-px bg-[color:var(--color-border-subtle)]" />
              <span>{dict.pages.login.feishuOr}</span>
              <span className="flex-1 h-px bg-[color:var(--color-border-subtle)]" />
            </div>
          )}
          {cfg.dev_mode && <LoginForm dict={dict.pages.login} />}
        </Card>
      </div>
    </AppShell>
  );
}

// safeNext keeps the ?next= redirect inside our origin. An attacker who
// crafts `/login?next=//evil.example.com` would otherwise turn our login
// success bounce into an open redirect.
function safeNext(next: string | undefined): string {
  if (!next || !next.startsWith("/") || next.startsWith("//")) return "/";
  return next;
}
