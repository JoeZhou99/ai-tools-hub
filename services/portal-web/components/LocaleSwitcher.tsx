"use client";

// Two-state language switcher in the top bar. We persist the choice in a
// cookie (1-year max-age, lax SameSite) so the next request — including
// server-rendered ones — picks it up via lib/i18n#getLocale.
//
// We deliberately avoid any URL/locale prefix scheme: every existing route
// stays valid, and bookmarks don't break when a user switches languages.

import { LOCALE_COOKIE, type Locale, SUPPORTED_LOCALES } from "@/lib/i18n-shared";
import { useRouter } from "next/navigation";
import { useTransition } from "react";

const LABELS: Record<Locale, string> = {
  en: "EN",
  "zh-CN": "中",
};

export function LocaleSwitcher({ current }: { current: Locale }) {
  const router = useRouter();
  const [pending, start] = useTransition();

  function setLocale(next: Locale) {
    if (next === current) return;
    // 1 year, root path, lax — survives bfcache and most CDN caches.
    document.cookie = `${LOCALE_COOKIE}=${next}; path=/; max-age=${60 * 60 * 24 * 365}; SameSite=Lax`;
    start(() => router.refresh());
  }

  return (
    <div
      role="group"
      aria-label="Language"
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
      {SUPPORTED_LOCALES.map((loc) => {
        const active = loc === current;
        return (
          <button
            key={loc}
            type="button"
            onClick={() => setLocale(loc)}
            disabled={pending}
            aria-pressed={active}
            className="cursor-pointer transition-colors"
            style={{
              fontFamily: "var(--font-mono)",
              fontSize: "11px",
              fontWeight: 510,
              padding: "3px 8px",
              borderRadius: "4px",
              color: active ? "var(--color-fg-primary)" : "var(--color-fg-muted)",
              background: active ? "var(--color-overlay-medium)" : "transparent",
              border: "none",
              lineHeight: 1.4,
            }}
          >
            {LABELS[loc]}
          </button>
        );
      })}
    </div>
  );
}
