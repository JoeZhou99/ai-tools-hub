import { AppShell } from "@/components/AppShell";
import { FeishuComplete } from "@/components/FeishuComplete";
import { Card, SectionLabel } from "@/components/ui";
import { getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";

// Landing page after portal-api finishes the Feishu OAuth exchange. The
// backend redirects here with the session token + identity in the query
// string; <FeishuComplete> reads them, sets cookies on portal-web's origin
// (matching the dev-login pattern), and navigates onward.
//
// We render shell + card so a user who lands here without query params (or
// sees a brief flash) gets a coherent screen rather than blank HTML.

export const dynamic = "force-dynamic";

export default async function FeishuCompletePage() {
  const [dict, locale, theme] = await Promise.all([getDictionary(), getLocale(), getTheme()]);
  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <div className="max-w-md">
        <SectionLabel>{dict.pages.login.eyebrow}</SectionLabel>
        <h1 className="text-h1 text-[color:var(--color-fg-primary)] mt-2">
          {dict.pages.login.feishuCompleting}
        </h1>
        <Card className="mt-6 p-5">
          <FeishuComplete
            completingLabel={dict.pages.login.feishuCompleting}
            failedLabel={dict.pages.login.feishuFailed}
            successLabel={dict.pages.login.successMessage}
          />
        </Card>
      </div>
    </AppShell>
  );
}
