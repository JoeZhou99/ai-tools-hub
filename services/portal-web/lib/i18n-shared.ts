// Client-safe i18n primitives — no `next/headers`, no dynamic imports.
//
// The LocaleSwitcher (a client component) reaches for these constants but
// must never see the server-only resolver in `./i18n.ts`. Keeping the
// constants here avoids dragging server-only modules into the client bundle.

export const LOCALE_COOKIE = "portal-locale";

export const SUPPORTED_LOCALES = ["en", "zh-CN"] as const;
export type Locale = (typeof SUPPORTED_LOCALES)[number];
export const DEFAULT_LOCALE: Locale = "en";

export function isLocale(value: string | undefined | null): value is Locale {
  return !!value && (SUPPORTED_LOCALES as readonly string[]).includes(value);
}

export function htmlLangFor(locale: Locale): string {
  return locale === "zh-CN" ? "zh-CN" : "en";
}
