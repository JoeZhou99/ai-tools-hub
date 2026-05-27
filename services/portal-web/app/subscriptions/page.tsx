import { AppShell } from "@/components/AppShell";
import { SubscriptionManager } from "@/components/SubscriptionManager";
import { Card, Code, Divider, MutedText, Pill, SectionLabel } from "@/components/ui";
import { isLoggedIn } from "@/lib/auth";
import { getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";
import Link from "next/link";

export const dynamic = "force-dynamic";

export default async function SubscriptionsPage() {
  const [dict, locale, loggedIn, theme] = await Promise.all([
    getDictionary(),
    getLocale(),
    isLoggedIn(),
    getTheme(),
  ]);

  // Keep this list in sync with cli/kai/internal/ide/ — Copilot is in the
  // backend's CHECK constraint as forward-compat but not yet wired into kai.
  const ides = [
    { name: "Cursor", value: "cursor" },
    { name: "Codex", value: "codex" },
    { name: "Claude Code", value: "claude" },
    { name: dict.pages.subscriptions.ideAll, value: "any" },
  ];

  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <SectionLabel>{dict.pages.subscriptions.eyebrow}</SectionLabel>
      <h1 className="text-h1 text-[color:var(--color-fg-primary)] mt-2">
        {dict.pages.subscriptions.title}
      </h1>
      <p className="text-body text-[color:var(--color-fg-muted)] max-w-2xl mt-3">
        {dict.pages.subscriptions.intro}
      </p>

      <Divider className="mt-8" />

      {/* My subscriptions — the actually-actionable bit goes first when the
          user is signed in. Docs and CLI snippets follow as reference. */}
      <section className="mt-8">
        {loggedIn ? (
          <SubscriptionManager dict={dict.pages.subscriptions} />
        ) : (
          <Card className="p-6 max-w-2xl">
            <p className="text-small text-[color:var(--color-fg-muted)]">
              {dict.pages.subscriptions.loginRequired}{" "}
              <Link href="/login" className="text-[color:var(--color-accent)] hover:underline">
                {dict.topbar.signIn}
              </Link>
            </p>
          </Card>
        )}
      </section>

      <Divider className="mt-10" />

      {/* How it works */}
      <section className="mt-8">
        <SectionLabel>{dict.pages.subscriptions.conceptEyebrow}</SectionLabel>
        <Card className="mt-4 max-w-2xl overflow-hidden">
          <ol className="divide-y divide-[color:var(--color-border-subtle)]">
            <Step n={1}>{dict.pages.subscriptions.conceptStep1}</Step>
            <Step n={2}>
              {dict.pages.subscriptions.conceptStep2_part1}
              <Code>kai sync</Code>
              {dict.pages.subscriptions.conceptStep2_part2}
            </Step>
            <Step n={3}>{dict.pages.subscriptions.conceptStep3}</Step>
          </ol>
        </Card>
      </section>

      <Divider className="mt-10" />

      {/* Supported IDEs */}
      <section className="mt-8">
        <SectionLabel>{dict.pages.subscriptions.ideEyebrow}</SectionLabel>
        <p className="text-small text-[color:var(--color-fg-secondary)] mt-3 max-w-2xl">
          {dict.pages.subscriptions.ideDescription}
        </p>
        <div className="mt-4 flex flex-wrap gap-2">
          {ides.map((ide) => (
            <Pill key={ide.value}>
              <span className="text-[color:var(--color-fg-secondary)]">{ide.name}</span>
              <MutedText
                className="ml-1.5"
                style={{ fontSize: "10px", fontWeight: 510 } as React.CSSProperties}
              >
                {ide.value}
              </MutedText>
            </Pill>
          ))}
        </div>
      </section>

      <Divider className="mt-10" />

      {/* CLI commands */}
      <section className="mt-8">
        <SectionLabel>{dict.pages.subscriptions.cliEyebrow}</SectionLabel>
        <p className="text-small text-[color:var(--color-fg-secondary)] mt-3">
          {dict.pages.subscriptions.cliIntro}
        </p>
        <div className="mt-4 grid gap-3 max-w-2xl">
          <CliCard label={dict.pages.subscriptions.cliSubscribeLabel}>
            kai subscribe mcp/team-pay/echo --ide cursor
          </CliCard>
          <CliCard label={dict.pages.subscriptions.cliListLabel}>kai subscriptions</CliCard>
          <CliCard label={dict.pages.subscriptions.cliSyncLabel}>kai sync</CliCard>
          <CliCard label={dict.pages.subscriptions.cliUnsubscribeLabel}>
            kai unsubscribe mcp/team-pay/echo --ide cursor
          </CliCard>
        </div>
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

function CliCard({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <Card className="p-4">
      <SectionLabel>{label}</SectionLabel>
      <Code className="mt-2 block">{children}</Code>
    </Card>
  );
}
