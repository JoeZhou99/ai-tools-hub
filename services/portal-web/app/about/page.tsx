// /about — the splash / onboarding explainer.
//
// Re-interprets the well-known "5-minute AI host setup" infographic with
// AIHub's actual primitives: kai's real subcommands as the six-step flow,
// the roadmap section is honest about what we *haven't* shipped yet, and
// the stats strip pulls live counts from portal-api (graceful fallback
// when the API is unreachable, matching the catalog page's behaviour).
//
// Server component end-to-end; only the IDE compat marquee uses inline
// SVG. No client JS.

import { AppShell } from "@/components/AppShell";
import { CopyCommandButton } from "@/components/CopyCommandButton";
import { Badge, Card, Code, Divider, LinkButton, SectionLabel } from "@/components/ui";
import { type Package, listPackages } from "@/lib/api";
import { type Dictionary, getDictionary, getLocale } from "@/lib/i18n";
import { getTheme } from "@/lib/theme";
import Link from "next/link";

export const dynamic = "force-dynamic";

export default async function AboutPage() {
  const [dict, locale, theme] = await Promise.all([getDictionary(), getLocale(), getTheme()]);

  // Best-effort live stats. The catalog page handles unreachable API by
  // showing a banner; here we just dim the stats — the splash should
  // never *fail* because portal-api is napping.
  let packages: Package[] = [];
  try {
    packages = await listPackages({});
  } catch {
    /* swallow — fall through to placeholder dashes */
  }
  const mcpCount = packages.filter((p) => p.kind === "mcp").length;
  const skillCount = packages.filter((p) => p.kind === "skill").length;
  const teamCount = new Set(packages.map((p) => p.namespace)).size;
  const dash = dict.pages.about.statUnavailable;
  const stats = {
    mcp: packages.length ? mcpCount.toString() : dash,
    skill: packages.length ? skillCount.toString() : dash,
    teams: packages.length ? teamCount.toString() : dash,
    ides: IDES.length.toString(),
  };

  return (
    <AppShell dict={dict} locale={locale} theme={theme}>
      <Hero dict={dict} />
      <InstallKai dict={dict} />
      <Compatibility dict={dict} />
      <Stats dict={dict} stats={stats} />
      <Flow dict={dict} />
      <Roadmap dict={dict} />
      <Why dict={dict} />
      <FinalCta dict={dict} />
    </AppShell>
  );
}

/* ----------------------------- Hero ----------------------------- */

function Hero({ dict }: { dict: Dictionary }) {
  const t = dict.pages.about;
  return (
    <section className="pt-4 pb-10">
      <SectionLabel>{t.heroEyebrow}</SectionLabel>
      {/* Two-line headline rendered as separate <h1>+<p> elements rather
       * than one <h1> with a <br />. Why:
       *   1. Each line gets its own balanced text-wrap context.
       *   2. CJK phrases never split mid-word (word-break: keep-all).
       *   3. Line 2 can size down responsively without dragging line 1.
       * The visual hierarchy (white display → indigo display) reads as a
       * single composed headline. */}
      <h1
        className="mt-4 text-display text-balance text-[color:var(--color-fg-primary)] max-w-[58rem]"
        style={{ fontWeight: 510, wordBreak: "keep-all" }}
      >
        {t.heroHeadingLine1}
      </h1>
      <p
        className="mt-2 text-display text-balance text-[color:var(--color-accent-hover)] max-w-[58rem]"
        style={{ fontWeight: 510, wordBreak: "keep-all" }}
      >
        {t.heroHeadingLine2}
      </p>
      <p className="mt-6 text-body-lg text-pretty text-[color:var(--color-fg-secondary)] max-w-[42rem]">
        {t.heroSub_part1}
        <Code>kai install</Code>
        {t.heroSub_part2}
      </p>
      <div className="mt-7 flex items-center gap-3 flex-wrap">
        <LinkButton href="/" variant="primary">
          {t.heroPrimaryCta}
        </LinkButton>
        <LinkButton href="/publish" variant="ghost">
          {t.heroSecondaryCta}
        </LinkButton>
      </div>
    </section>
  );
}

/* ----------------------------- Install kai ----------------------------- */

// Single-purpose "how do I actually get the CLI" card. Placed right under
// the hero so it's the first concrete thing a visitor can do. The terminal
// block is real-text-in-a-<pre> so users can select/copy it manually too;
// the dedicated Copy button is the affordance, not a substitute.
function InstallKai({ dict }: { dict: Dictionary }) {
  const t = dict.pages.about;
  return (
    <section className="mt-10">
      <SectionLabel>{t.installEyebrow}</SectionLabel>
      <h2
        className="mt-3 text-h1 text-balance text-[color:var(--color-fg-primary)] max-w-3xl"
        style={{ wordBreak: "keep-all" }}
      >
        {t.installHeading}
      </h2>
      <p className="mt-3 text-body text-[color:var(--color-fg-muted)] max-w-2xl">
        {t.installSub}
      </p>

      <Card className="mt-6 overflow-hidden p-0">
        <div
          className="flex items-center justify-between gap-3 px-5 py-3 border-b border-[color:var(--color-border-subtle)]"
          style={{ background: "var(--color-overlay-faint)" }}
        >
          <div className="flex items-center gap-2.5">
            <span
              aria-hidden
              className="inline-flex gap-1.5"
              style={{ transform: "translateY(-1px)" }}
            >
              <span className="w-2.5 h-2.5 rounded-full bg-[#ff5f57]" />
              <span className="w-2.5 h-2.5 rounded-full bg-[#febc2e]" />
              <span className="w-2.5 h-2.5 rounded-full bg-[#28c840]" />
            </span>
            <span
              className="text-[color:var(--color-fg-muted)] uppercase"
              style={{ fontSize: "10px", fontWeight: 510, letterSpacing: "0.12em" }}
            >
              {t.installCommandLabel}
            </span>
          </div>
          <CopyCommandButton
            command={t.installCommand}
            label={t.installCopyLabel}
            copiedLabel={t.installCopiedLabel}
          />
        </div>
        <pre
          className="text-mono px-5 py-5 overflow-x-auto text-[color:var(--color-fg-primary)]"
          style={{ fontSize: "13.5px", lineHeight: 1.6 }}
        >
          <span className="text-[color:var(--color-fg-muted)] select-none">$ </span>
          {t.installCommand}
        </pre>
        <div
          className="px-5 py-3 flex items-center justify-between gap-3 border-t border-[color:var(--color-border-subtle)]"
          style={{ background: "var(--color-overlay-faint)" }}
        >
          <div className="flex items-center gap-2">
            <span
              className="text-[color:var(--color-fg-muted)] uppercase"
              style={{ fontSize: "10px", fontWeight: 510, letterSpacing: "0.12em" }}
            >
              {t.installPinLabel}
            </span>
            <Code className="text-[12px]">KAI_VERSION=v0.1.0</Code>
          </div>
          <CopyCommandButton
            command={t.installPinCommand}
            label={t.installCopyLabel}
            copiedLabel={t.installCopiedLabel}
          />
        </div>
      </Card>

      <ul
        className="mt-4 grid gap-2 sm:grid-cols-3 text-[color:var(--color-fg-muted)]"
        style={{ fontSize: "12.5px", lineHeight: 1.5 }}
      >
        <li className="flex items-start gap-2">
          <span
            aria-hidden
            className="mt-1 w-1 h-1 rounded-full shrink-0"
            style={{ background: "var(--color-accent)" }}
          />
          <span>{t.installFootnoteVpn}</span>
        </li>
        <li className="flex items-start gap-2">
          <span
            aria-hidden
            className="mt-1 w-1 h-1 rounded-full shrink-0"
            style={{ background: "var(--color-accent)" }}
          />
          <span>{t.installFootnoteUpgrade}</span>
        </li>
        <li className="flex items-start gap-2">
          <span
            aria-hidden
            className="mt-1 w-1 h-1 rounded-full shrink-0"
            style={{ background: "var(--color-accent)" }}
          />
          <span>
            {t.installFootnoteUninstall_part1}
            <Code className="text-[11.5px]">{t.installFootnoteUninstall_part2}</Code>
          </span>
        </li>
      </ul>
    </section>
  );
}

/* ------------------------- Compatibility ------------------------- */

// IDEs the kai CLI actually writes config for today — see
// cli/kai/internal/ide/. Anything beyond this list (Windsurf, Trae,
// OpenCode) is roadmap, not shipped, so we don't advertise it here.
const IDES = ["Cursor", "Codex", "Claude Code"] as const;

function Compatibility({ dict }: { dict: Dictionary }) {
  const t = dict.pages.about;
  return (
    <section className="mt-2">
      <Card className="p-5 flex items-center gap-5 flex-wrap">
        <SectionLabel className="shrink-0">{t.compatibilityLabel}</SectionLabel>
        <div className="flex items-center gap-2 flex-wrap">
          {IDES.map((ide) => (
            <span
              key={ide}
              className="inline-flex items-center gap-1.5 text-[color:var(--color-fg-secondary)]"
              style={{
                fontSize: "13px",
                fontWeight: 510,
                letterSpacing: "-0.13px",
                background: "var(--color-overlay-faint)",
                border: "1px solid var(--color-border-subtle)",
                borderRadius: "var(--radius-md)",
                padding: "4px 10px",
              }}
            >
              <span
                aria-hidden
                className="inline-block w-1 h-1 rounded-full"
                style={{ background: "var(--color-accent)" }}
              />
              {ide}
            </span>
          ))}
        </div>
      </Card>
    </section>
  );
}

/* ----------------------------- Stats ----------------------------- */

function Stats({
  dict,
  stats,
}: {
  dict: Dictionary;
  stats: { mcp: string; skill: string; teams: string; ides: string };
}) {
  const t = dict.pages.about;
  const rows: Array<{ value: string; label: string }> = [
    { value: stats.mcp, label: t.statMcps },
    { value: stats.skill, label: t.statSkills },
    { value: stats.teams, label: t.statTeams },
    { value: stats.ides, label: t.statIdes },
  ];
  return (
    <section className="mt-12">
      <SectionLabel>{t.statsEyebrow}</SectionLabel>
      <div className="mt-4 grid grid-cols-2 md:grid-cols-4 gap-3">
        {rows.map((r) => (
          <div
            key={r.label}
            className="card p-5 flex flex-col gap-1"
            style={{ background: "var(--color-overlay-faint)" }}
          >
            <span
              className="text-[color:var(--color-fg-primary)] tabular-nums"
              style={{
                fontSize: "2.25rem",
                lineHeight: 1.0,
                letterSpacing: "-0.704px",
                fontWeight: 510,
              }}
            >
              {r.value}
            </span>
            <span
              className="text-[color:var(--color-fg-muted)] uppercase mt-1"
              style={{ fontSize: "10px", fontWeight: 510, letterSpacing: "0.1em" }}
            >
              {r.label}
            </span>
          </div>
        ))}
      </div>
    </section>
  );
}

/* ----------------------------- Flow ----------------------------- */

function Flow({ dict }: { dict: Dictionary }) {
  const t = dict.pages.about;
  return (
    <section className="mt-16">
      <SectionLabel>{t.flowEyebrow}</SectionLabel>
      <h2
        className="mt-3 text-h1 text-balance text-[color:var(--color-fg-primary)] max-w-3xl"
        style={{ wordBreak: "keep-all" }}
      >
        {t.flowHeading}
      </h2>
      <p className="mt-3 text-body text-[color:var(--color-fg-muted)] max-w-2xl">{t.flowSub}</p>
      <Divider className="mt-6" />
      <ol className="mt-6 grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        <FlowStep
          n={1}
          title={t.step1Title}
          body={t.step1Body}
          stepLabel={t.stepLabel}
          snippet={<Code>{t.step1Snippet}</Code>}
          check={
            <>
              {t.step1Check_part1}
              <Code>kai --version</Code>
              {t.step1Check_part2}
            </>
          }
        />
        <FlowStep
          n={2}
          title={t.step2Title}
          body={t.step2Body}
          stepLabel={t.stepLabel}
          snippet={<Code>kai login</Code>}
          check={
            <>
              {t.step2Check_part1}
              <Code>kai whoami</Code>
              {t.step2Check_part2}
            </>
          }
        />
        <FlowStep
          n={3}
          title={t.step3Title}
          body={t.step3Body}
          stepLabel={t.stepLabel}
          snippet={<Code>kai search postgres</Code>}
          check={
            <>
              {t.step3Check_part1}
              <Link
                href="/"
                className="underline decoration-dotted underline-offset-2 text-[color:var(--color-accent-hover)]"
              >
                {dict.nav.catalog}
              </Link>
              {t.step3Check_part2}
            </>
          }
        />
        <FlowStep
          n={4}
          title={t.step4Title}
          body={t.step4Body}
          stepLabel={t.stepLabel}
          snippet={<Code>kai install mcp/data/postgres</Code>}
          check={
            <>
              {t.step4Check_part1}
              <Code>.cursor/mcp.json</Code>
              {t.step4Check_part2}
              <Code>.codex/config.toml</Code>
              {t.step4Check_part3}
              <Code>.claude/settings.json</Code>
              {t.step4Check_part4}
            </>
          }
        />
        <FlowStep
          n={5}
          title={t.step5Title}
          body={t.step5Body}
          stepLabel={t.stepLabel}
          snippet={
            <>
              <Code>kai subscribe mcp/data/postgres</Code>
              <span className="ml-2">
                <Code>kai sync</Code>
              </span>
            </>
          }
          check={
            <>
              {t.step5Check_part1}
              <Code>kai sync</Code>
              {t.step5Check_part2}
            </>
          }
        />
        <FlowStep
          n={6}
          title={t.step6Title}
          body={t.step6Body}
          stepLabel={t.stepLabel}
          snippet={<Code>kai publish skill/your-team/your-skill</Code>}
          check={
            <>
              {t.step6Check_part1}
              <Link
                href="/approvals"
                className="underline decoration-dotted underline-offset-2 text-[color:var(--color-accent-hover)]"
              >
                {dict.nav.approvals}
              </Link>
              {t.step6Check_part2}
            </>
          }
        />
      </ol>
    </section>
  );
}

function FlowStep({
  n,
  title,
  body,
  snippet,
  check,
  stepLabel,
}: {
  n: number;
  title: string;
  body: string;
  snippet: React.ReactNode;
  check: React.ReactNode;
  stepLabel: string;
}) {
  return (
    <li className="list-none">
      <Card className="p-5 h-full flex flex-col gap-3">
        <div className="flex items-baseline justify-between">
          <StepNumeral n={n} />
          <span
            className="text-[color:var(--color-fg-subtle)] uppercase"
            style={{ fontSize: "10px", fontWeight: 510, letterSpacing: "0.1em" }}
          >
            {stepLabel} {String(n).padStart(2, "0")}
          </span>
        </div>
        <h3
          className="text-[color:var(--color-fg-primary)]"
          style={{ fontSize: "16px", fontWeight: 590, letterSpacing: "-0.165px" }}
        >
          {title}
        </h3>
        <p
          className="text-[color:var(--color-fg-secondary)]"
          style={{ fontSize: "13px", lineHeight: 1.55, letterSpacing: "-0.13px" }}
        >
          {body}
        </p>
        <div className="mt-1 flex items-center flex-wrap gap-1.5">{snippet}</div>
        <p
          className="text-[color:var(--color-fg-muted)]"
          style={{ fontSize: "12px", lineHeight: 1.6 }}
        >
          {check}
        </p>
      </Card>
    </li>
  );
}

function StepNumeral({ n }: { n: number }) {
  return (
    <span
      aria-hidden
      className="text-[color:var(--color-accent-hover)] tabular-nums"
      style={{
        fontSize: "32px",
        fontWeight: 510,
        lineHeight: 1.0,
        letterSpacing: "-0.704px",
        opacity: 0.85,
      }}
    >
      {String(n).padStart(2, "0")}
    </span>
  );
}

/* --------------------------- Roadmap --------------------------- */

function Roadmap({ dict }: { dict: Dictionary }) {
  const t = dict.pages.about;
  return (
    <section className="mt-20">
      <SectionLabel>{t.roadmapEyebrow}</SectionLabel>
      <h2
        className="mt-3 text-h1 text-balance text-[color:var(--color-fg-primary)] max-w-3xl"
        style={{ wordBreak: "keep-all" }}
      >
        {t.roadmapHeading}
      </h2>
      <p className="mt-3 text-body text-[color:var(--color-fg-muted)] max-w-2xl">{t.roadmapSub}</p>
      <Divider className="mt-6" />
      <div className="mt-6 grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        <RoadmapCard
          title={t.roadmap1Title}
          badge={t.roadmapBadgeLabel}
          body={
            <>
              {t.roadmap1Body_part1}
              <Code>.kai/</Code>
              {t.roadmap1Body_part2}
            </>
          }
        />
        <RoadmapCard
          title={t.roadmap2Title}
          badge={t.roadmapBadgeLabel}
          body={
            <>
              {t.roadmap2Body_part1}
              <Code>AGENTS.md</Code>
              {t.roadmap2Body_part2}
              <Code>CLAUDE.md</Code>
              {t.roadmap2Body_part3}
              <Code>.cursorrules</Code>
              {t.roadmap2Body_part4}
              <Code>.windsurfrules</Code>
              {t.roadmap2Body_part5}
            </>
          }
        />
        <RoadmapCard
          title={t.roadmap3Title}
          badge={t.roadmapBadgeLabel}
          body={
            <>
              {t.roadmap3Body_part1}
              <Code>.kai/memory/</Code>
              {t.roadmap3Body_part2}
              <Code>~/.kai/memory/</Code>
              {t.roadmap3Body_part3}
            </>
          }
        />
        <RoadmapCard
          title={t.roadmap4Title}
          badge={t.roadmapBadgeLabel}
          body={
            <>
              {t.roadmap4Body_part1}
              <Code>kai bundle install data-science</Code>
              {t.roadmap4Body_part2}
              <Code>frontend</Code>
              {t.roadmap4Body_part3}
              <Code>sre</Code>
              {t.roadmap4Body_part4}
            </>
          }
        />
        <RoadmapCard title={t.roadmap5Title} badge={t.roadmapBadgeLabel} body={t.roadmap5Body} />
        <RoadmapCard
          title={t.roadmap6Title}
          badge={t.roadmapBadgeLabel}
          body={
            <>
              {t.roadmap6Body_part1}
              <Code>agentskills.io</Code>
              {t.roadmap6Body_part2}
            </>
          }
        />
      </div>
    </section>
  );
}

function RoadmapCard({
  title,
  badge,
  body,
}: {
  title: string;
  badge: string;
  body: React.ReactNode;
}) {
  return (
    <Card className="p-5 h-full flex flex-col gap-2.5">
      <div className="flex items-start justify-between gap-3">
        <h3
          className="text-[color:var(--color-fg-primary)] text-balance"
          style={{ fontSize: "16px", fontWeight: 590, letterSpacing: "-0.165px" }}
        >
          {title}
        </h3>
        <Badge className="shrink-0">{badge}</Badge>
      </div>
      <p
        className="text-[color:var(--color-fg-secondary)]"
        style={{ fontSize: "13px", lineHeight: 1.6, letterSpacing: "-0.13px" }}
      >
        {body}
      </p>
    </Card>
  );
}

/* ----------------------------- Why ----------------------------- */

function Why({ dict }: { dict: Dictionary }) {
  const t = dict.pages.about;
  const rows: Array<{ title: string; body: string; glyph: React.ReactNode }> = [
    { title: t.why1Title, body: t.why1Body, glyph: <GlyphBook /> },
    { title: t.why2Title, body: t.why2Body, glyph: <GlyphSync /> },
    { title: t.why3Title, body: t.why3Body, glyph: <GlyphShield /> },
    { title: t.why4Title, body: t.why4Body, glyph: <GlyphBlocks /> },
  ];
  return (
    <section className="mt-20">
      <SectionLabel>{t.whyEyebrow}</SectionLabel>
      <div className="mt-4 grid gap-3 md:grid-cols-2 xl:grid-cols-4">
        {rows.map((r) => (
          <Card key={r.title} className="p-5 h-full flex flex-col gap-3">
            <div className="text-[color:var(--color-accent-hover)]">{r.glyph}</div>
            <h3
              className="text-[color:var(--color-fg-primary)]"
              style={{ fontSize: "15px", fontWeight: 590, letterSpacing: "-0.165px" }}
            >
              {r.title}
            </h3>
            <p
              className="text-[color:var(--color-fg-muted)]"
              style={{ fontSize: "13px", lineHeight: 1.6, letterSpacing: "-0.13px" }}
            >
              {r.body}
            </p>
          </Card>
        ))}
      </div>
    </section>
  );
}

/* --------------------------- Final CTA --------------------------- */

function FinalCta({ dict }: { dict: Dictionary }) {
  const t = dict.pages.about;
  return (
    <section className="mt-20 mb-6">
      <Card
        className="p-8 flex flex-col items-start gap-4"
        style={{ background: "var(--color-overlay-subtle)" }}
      >
        <SectionLabel>{t.finalEyebrow}</SectionLabel>
        <h2 className="text-h2 text-[color:var(--color-fg-primary)] max-w-2xl">{t.finalHeading}</h2>
        <p className="text-body text-[color:var(--color-fg-muted)] max-w-xl">{t.finalSub}</p>
        <div className="flex items-center gap-3 flex-wrap">
          <LinkButton href="/" variant="primary">
            {t.finalPrimaryCta}
          </LinkButton>
          <LinkButton href="/publish" variant="ghost">
            {t.finalSecondaryCta}
          </LinkButton>
          <Badge>v0 · M2</Badge>
        </div>
      </Card>
    </section>
  );
}

/* --------------------------- Glyphs --------------------------- */
// Hand-rolled rather than pulling lucide-react — the design system is
// deliberately icon-light, and we only need four here. 18×18, 1.5px
// stroke, currentColor.

function GlyphBook() {
  return (
    <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <path
        d="M4 4.5A1.5 1.5 0 0 1 5.5 3H10v13H5.5A1.5 1.5 0 0 1 4 14.5v-10ZM16 4.5A1.5 1.5 0 0 0 14.5 3H10v13h4.5a1.5 1.5 0 0 0 1.5-1.5v-10Z"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinejoin="round"
      />
      <path d="M10 3v13" stroke="currentColor" strokeWidth="1.4" />
    </svg>
  );
}

function GlyphSync() {
  return (
    <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <path
        d="M16 5.5A6 6 0 0 0 4.5 7.5M4 14.5A6 6 0 0 0 15.5 12.5"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
      />
      <path
        d="M13 5.5h3v-3M7 14.5H4v3"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function GlyphShield() {
  return (
    <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <path
        d="M10 2.5 4.5 4.5v5c0 3.5 2.5 6.5 5.5 8 3-1.5 5.5-4.5 5.5-8v-5L10 2.5Z"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinejoin="round"
      />
      <path
        d="m7.5 10 2 2 3.5-4"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function GlyphBlocks() {
  return (
    <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <rect x="3" y="3" width="6" height="6" rx="1" stroke="currentColor" strokeWidth="1.4" />
      <rect x="11" y="3" width="6" height="6" rx="1" stroke="currentColor" strokeWidth="1.4" />
      <rect x="3" y="11" width="6" height="6" rx="1" stroke="currentColor" strokeWidth="1.4" />
      <rect x="11" y="11" width="6" height="6" rx="1" stroke="currentColor" strokeWidth="1.4" />
    </svg>
  );
}
