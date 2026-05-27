import { AppShell } from "@/components/AppShell";
import { CliAuthorize } from "@/components/CliAuthorize";
import { Card, SectionLabel } from "@/components/ui";
import { getCurrentUser } from "@/lib/auth";
import { getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";
import { redirect } from "next/navigation";

// Browser confirmation page for the OAuth device flow that kai uses.
//
// kai prints "open this URL in your browser" pointing here, with
// device_code + user_code in the query. The user signs in (handled by
// middleware → /login?next=) if needed, then this page asks them to
// confirm the user_code matches what's in their terminal before binding
// the device to their session.

export const dynamic = "force-dynamic";

interface PageProps {
  searchParams: Promise<{ device_code?: string; user_code?: string }>;
}

export default async function CliAuthorizePage({ searchParams }: PageProps) {
  const params = await searchParams;
  const [dict, locale, theme, user] = await Promise.all([
    getDictionary(),
    getLocale(),
    getTheme(),
    getCurrentUser(),
  ]);
  if (!user) {
    // Middleware should have already caught this, but if the cookie was
    // deleted between request and render, fall back gracefully.
    const next = encodeURIComponent(
      `/cli/authorize?device_code=${params.device_code ?? ""}&user_code=${params.user_code ?? ""}`,
    );
    redirect(`/login?next=${next}`);
  }
  if (!params.device_code || !params.user_code) {
    redirect("/");
  }
  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <div className="max-w-md">
        <SectionLabel>{dict.pages.cliAuthorize.eyebrow}</SectionLabel>
        <h1 className="text-h1 text-[color:var(--color-fg-primary)] mt-2">
          {dict.pages.cliAuthorize.title}
        </h1>
        <p className="text-body text-[color:var(--color-fg-muted)] mt-3">
          {dict.pages.cliAuthorize.intro}
        </p>
        <Card className="mt-6 p-5">
          <CliAuthorize
            deviceCode={params.device_code}
            userCode={params.user_code}
            userEmail={user.email}
            displayName={user.display_name ?? user.email}
            dict={dict.pages.cliAuthorize}
          />
        </Card>
      </div>
    </AppShell>
  );
}
