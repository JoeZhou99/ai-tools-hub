// AppShell renders the Linear-style chrome: sticky top bar with the brand
// mark + actions, a quiet sidebar with primary navigation, and a generous
// content area on the canvas background.
//
// The shell is a server component; only the LocaleSwitcher slice is
// client-side (because it writes a cookie). All copy comes through the
// dictionary so EN/ZH switch with no string drift.

import { getCurrentUser, isLoggedIn } from "@/lib/auth";
import type { Dictionary, Locale } from "@/lib/i18n";
import type { Theme } from "@/lib/theme-shared";
import Link from "next/link";
import type { ReactNode } from "react";
import { LocaleSwitcher } from "./LocaleSwitcher";
import { NavLink } from "./NavLink";
import { ThemeSwitcher } from "./ThemeSwitcher";
import { UserMenu } from "./UserMenu";

interface NavSpec {
  href: string;
  label: string;
  section?: string;
  // requiresAuth=true items are hidden from the sidebar for logged-out
  // visitors. Public docs (/publish reads as CLI reference) and discovery
  // pages stay visible so anonymous users can still browse.
  requiresAuth?: boolean;
}

function buildNav(d: Dictionary): NavSpec[] {
  return [
    // Headerless leading entry — sits above the first section as the
    // splash/onboarding doorway. The grouping logic in `Sidebar` puts
    // section-less items that precede any section into a leading group
    // without a label.
    { href: "/about", label: d.nav.about },
    { href: "/", label: d.nav.catalog, section: d.nav.sectionDiscover },
    { href: "/?kind=mcp", label: d.nav.mcpServers },
    { href: "/?kind=skill", label: d.nav.skills },
    {
      href: "/subscriptions",
      label: d.nav.subscriptions,
      section: d.nav.sectionPersonal,
      requiresAuth: true,
    },
    { href: "/approvals", label: d.nav.approvals, requiresAuth: true },
    { href: "/publish", label: d.nav.publish },
    {
      href: "/settings",
      label: d.nav.settings,
      section: d.nav.sectionAccount,
      requiresAuth: true,
    },
  ];
}

// AppShell is async because it owns the single auth lookup and propagates
// the result to both TopBar (sign-in button vs. user menu) and Sidebar
// (hide auth-gated entries when logged out). Callers no longer have to
// pass loggedIn explicitly.
export async function AppShell({
  children,
  dict,
  locale,
  theme,
}: {
  children: ReactNode;
  dict: Dictionary;
  locale: Locale;
  theme: Theme;
}) {
  const loggedIn = await isLoggedIn();
  const user = loggedIn ? await getCurrentUser() : null;
  const nav = buildNav(dict).filter((n) => loggedIn || !n.requiresAuth);

  return (
    <div className="min-h-screen flex flex-col bg-[color:var(--color-bg-canvas)]">
      <TopBar dict={dict} locale={locale} theme={theme} loggedIn={loggedIn} user={user} />
      <div className="flex-1 grid" style={{ gridTemplateColumns: "240px 1fr" }}>
        <Sidebar nav={nav} />
        <main className="px-10 py-10 max-w-[1200px] w-full">{children}</main>
      </div>
    </div>
  );
}

function TopBar({
  dict,
  locale,
  theme,
  loggedIn,
  user,
}: {
  dict: Dictionary;
  locale: Locale;
  theme: Theme;
  loggedIn: boolean;
  user: Awaited<ReturnType<typeof getCurrentUser>> | null;
}) {
  return (
    <header
      className="sticky top-0 z-20 backdrop-blur-md"
      style={{
        background: "color-mix(in oklab, var(--color-bg-panel) 88%, transparent)",
        borderBottom: "1px solid var(--color-border-subtle)",
      }}
    >
      <div className="h-14 flex items-center justify-between px-6">
        <Link href="/" className="flex items-center gap-2.5 group">
          <BrandMark />
          <span
            className="text-[color:var(--color-fg-primary)] tracking-[-0.012em]"
            style={{ fontWeight: 510, fontSize: "14px" }}
          >
            {dict.brand.name}
          </span>
          <span
            className="text-[color:var(--color-fg-subtle)]"
            style={{ fontWeight: 510, fontSize: "12px" }}
          >
            {dict.brand.role}
          </span>
        </Link>
        <div className="flex items-center gap-3">
          <ThemeSwitcher
            current={theme}
            labels={{
              dark: dict.topbar.themeDark,
              light: dict.topbar.themeLight,
              themeLabel: dict.topbar.themeLabel,
            }}
          />
          <LocaleSwitcher current={locale} />
          {loggedIn && user ? (
            <UserMenu
              user={user}
              labels={{
                signOut: dict.topbar.signOut,
                adminBadge: dict.topbar.adminBadge,
                settings: dict.nav.settings,
              }}
            />
          ) : (
            <Link href="/login" className="btn-ghost cursor-pointer">
              {dict.topbar.signIn}
            </Link>
          )}
        </div>
      </div>
    </header>
  );
}

function Sidebar({ nav }: { nav: NavSpec[] }) {
  // Group nav by section while keeping header-less items above the first label.
  const groups: Array<{ section: string | null; items: NavSpec[] }> = [];
  for (const item of nav) {
    if (item.section) {
      groups.push({ section: item.section, items: [item] });
    } else if (groups.length > 0) {
      groups[groups.length - 1].items.push(item);
    } else {
      groups.push({ section: null, items: [item] });
    }
  }

  return (
    <aside
      className="border-r border-[color:var(--color-border-subtle)] py-6 px-3"
      style={{ background: "var(--color-bg-panel)" }}
    >
      <nav className="flex flex-col gap-5">
        {groups.map((g, i) => (
          <div key={i} className="flex flex-col gap-0.5">
            {g.section && (
              <div
                className="px-3 pb-1.5 text-[color:var(--color-fg-subtle)] uppercase"
                style={{
                  fontSize: "10px",
                  fontWeight: 510,
                  letterSpacing: "0.1em",
                }}
              >
                {g.section}
              </div>
            )}
            {g.items.map((item) => (
              <NavLink
                key={item.href + item.label}
                href={item.href}
                className="px-3 py-1.5 rounded-md text-[color:var(--color-fg-secondary)] hover:bg-[color:var(--color-overlay-subtle)] hover:text-[color:var(--color-fg-primary)] transition-colors"
                style={{ fontSize: "13px", fontWeight: 510 }}
              >
                {item.label}
              </NavLink>
            ))}
          </div>
        ))}
      </nav>
    </aside>
  );
}

function BrandMark() {
  return (
    <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <rect
        x="2.5"
        y="2.5"
        width="15"
        height="15"
        rx="3"
        stroke="var(--color-accent-hover)"
        strokeOpacity="0.55"
        strokeWidth="1.25"
      />
      <rect x="6" y="6" width="8" height="8" rx="1.5" fill="var(--color-brand)" />
    </svg>
  );
}
