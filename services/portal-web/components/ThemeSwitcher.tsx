"use client";

// Two-state theme switcher in the top bar. Persists the choice in a cookie
// (1-year max-age, lax SameSite) and immediately updates the DOM attribute
// so the visual switch is instant — the server round-trip via router.refresh()
// reconciles the HTML afterward.

import { SUPPORTED_THEMES, THEME_COOKIE, type Theme } from "@/lib/theme-shared";
import { useRouter } from "next/navigation";
import { useTransition } from "react";

function ThemeIcon({ theme }: { theme: Theme }) {
  if (theme === "light") {
    return (
      <svg
        width="14"
        height="14"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
      >
        <circle cx="12" cy="12" r="5" />
        <line x1="12" y1="1" x2="12" y2="3" />
        <line x1="12" y1="21" x2="12" y2="23" />
        <line x1="4.22" y1="4.22" x2="5.64" y2="5.64" />
        <line x1="18.36" y1="18.36" x2="19.78" y2="19.78" />
        <line x1="1" y1="12" x2="3" y2="12" />
        <line x1="21" y1="12" x2="23" y2="12" />
        <line x1="4.22" y1="19.78" x2="5.64" y2="18.36" />
        <line x1="18.36" y1="5.64" x2="19.78" y2="4.22" />
      </svg>
    );
  }
  return (
    <svg
      width="14"
      height="14"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
    </svg>
  );
}

export function ThemeSwitcher({
  current,
  labels,
}: {
  current: Theme;
  labels: { dark: string; light: string; themeLabel: string };
}) {
  const router = useRouter();
  const [pending, start] = useTransition();

  function setTheme(next: Theme) {
    if (next === current) return;
    document.cookie = `${THEME_COOKIE}=${next}; path=/; max-age=${60 * 60 * 24 * 365}; SameSite=Lax`;
    document.documentElement.setAttribute("data-theme", next);
    start(() => router.refresh());
  }

  return (
    <div
      role="group"
      aria-label={labels.themeLabel}
      className="inline-flex items-center"
      style={{
        background: "var(--color-overlay-faint)",
        border: "1px solid var(--color-border-default)",
        borderRadius: "6px",
        padding: "2px",
        opacity: pending ? 0.6 : 1,
        transition: "opacity 120ms ease",
      }}
    >
      {SUPPORTED_THEMES.map((t) => {
        const active = t === current;
        return (
          <button
            key={t}
            type="button"
            onClick={() => setTheme(t)}
            disabled={pending}
            aria-pressed={active}
            title={labels[t]}
            className="cursor-pointer transition-colors inline-flex items-center justify-center"
            style={{
              fontSize: "11px",
              fontWeight: 510,
              padding: "3px 6px",
              borderRadius: "4px",
              color: active ? "var(--color-fg-primary)" : "var(--color-fg-muted)",
              background: active ? "var(--color-overlay-medium)" : "transparent",
              border: "none",
              lineHeight: 1.4,
            }}
          >
            <ThemeIcon theme={t} />
          </button>
        );
      })}
    </div>
  );
}
