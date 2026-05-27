// Custom 404. Wrapped in AppShell so the chrome (sidebar + topbar + theme)
// stays consistent — the bare Next.js default looked like a broken deploy.
//
// Triggered by:
//   - any unmatched URL (Next.js routes here automatically)
//   - explicit notFound() calls in dynamic routes (e.g. the package detail
//     page when portal-api returns 404)

import { AppShell } from "@/components/AppShell";
import { LinkButton, SectionLabel } from "@/components/ui";
import { getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";

export default async function NotFoundPage() {
  const [dict, locale, theme] = await Promise.all([
    getDictionary(),
    getLocale(),
    getTheme(),
  ]);
  const t = dict.notFound;
  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <div className="pt-10 pb-16 max-w-2xl">
        <SectionLabel>{t.eyebrow}</SectionLabel>
        <h1 className="mt-3 text-h1 text-[color:var(--color-fg-primary)]">{t.title}</h1>
        <p className="mt-3 text-body text-[color:var(--color-fg-muted)]">{t.body}</p>
        <div className="mt-7 flex items-center gap-3 flex-wrap">
          <LinkButton href="/" variant="primary">
            {t.ctaCatalog}
          </LinkButton>
          <LinkButton href="/about" variant="ghost">
            {t.ctaAbout}
          </LinkButton>
        </div>
      </div>
    </AppShell>
  );
}
