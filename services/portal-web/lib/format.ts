// Locale-aware formatters. Both client and server safe — pure functions
// over Intl primitives.
//
// Why a single source of truth: previously `app/packages/.../page.tsx` and
// `app/publish/page.tsx` each defined their own `formatTime` that did
// `toISOString().slice(0, 16) + " UTC"`. That ignores user locale (zh-CN
// users got "2026-05-09 07:14 UTC" instead of "2026年5月9日 15:14") and
// renders UTC even though the value almost always represents a local
// publishing event. Centralizing here lets us pass the resolved locale
// from the page through to a single formatter.

import type { Locale } from "./i18n-shared";

// Intl.DateTimeFormat tags are very close to our locale codes; the only
// thing to watch is that older Node/Safari may not have a "zh-CN" zh-Hans
// data table. Casting through string keeps TS happy.
function bcp47(locale: Locale): string {
  return locale;
}

// formatTime renders a timestamp the way each locale formats date+time
// in conversation. Examples:
//   en    → "May 9, 2026, 3:14 PM"
//   zh-CN → "2026年5月9日 15:14"
//
// Defaults: short month, numeric day/year, hour+minute (no seconds — the
// extra precision was always noise for "when was this published"). Time
// zone is the user's local zone, NOT UTC, because publishing time is
// experienced as a local event.
export function formatTime(iso: string, locale: Locale): string {
  if (!iso) return "—";
  try {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return new Intl.DateTimeFormat(bcp47(locale), {
      year: "numeric",
      month: locale === "zh-CN" ? "long" : "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
      hour12: locale !== "zh-CN", // zh-CN convention is 24-hour
    }).format(d);
  } catch {
    return iso;
  }
}
