// Server-side i18n: cookie + Accept-Language → locale → dictionary.
//
// This module is server-only (it imports `next/headers`). Anything a client
// component needs lives in `./i18n-shared.ts`.

import { cookies, headers } from "next/headers";
import type en from "./dictionaries/en";
import { DEFAULT_LOCALE, LOCALE_COOKIE, type Locale, isLocale } from "./i18n-shared";

// Re-export the shared primitives so server code can keep importing from
// a single place. Client code must import from `./i18n-shared` directly.
export {
  DEFAULT_LOCALE,
  LOCALE_COOKIE,
  SUPPORTED_LOCALES,
  htmlLangFor,
  isLocale,
} from "./i18n-shared";
export type { Locale } from "./i18n-shared";

// Widen string literals from `as const` back to `string` (so zh-CN values
// don't have to match the English copy verbatim) while keeping function
// signatures intact (so we still get arity-checked formatters).
type Widen<T> = T extends string
  ? string
  : T extends (...args: infer A) => infer R
    ? (...args: A) => R
    : T extends readonly (infer U)[]
      ? Widen<U>[]
      : T extends object
        ? { [K in keyof T]: Widen<T[K]> }
        : T;

export type Dictionary = Widen<typeof en>;

// Pull a locale out of an `Accept-Language` header. We only honour the first
// q=1.0 entry — kid-glove parsing is overkill for a 2-locale app.
function parseAcceptLanguage(header: string | null): Locale | null {
  if (!header) return null;
  const tags = header.split(",").map((t) => t.split(";")[0].trim().toLowerCase());
  for (const tag of tags) {
    if (tag.startsWith("zh")) return "zh-CN";
    if (tag.startsWith("en")) return "en";
  }
  return null;
}

export async function getLocale(): Promise<Locale> {
  const cookieStore = await cookies();
  const fromCookie = cookieStore.get(LOCALE_COOKIE)?.value;
  if (isLocale(fromCookie)) return fromCookie;

  const hdrs = await headers();
  const fromHeader = parseAcceptLanguage(hdrs.get("accept-language"));
  if (fromHeader) return fromHeader;

  return DEFAULT_LOCALE;
}

export async function getDictionary(): Promise<Dictionary> {
  const locale = await getLocale();
  return getDictionaryFor(locale);
}

export async function getDictionaryFor(locale: Locale): Promise<Dictionary> {
  switch (locale) {
    case "zh-CN":
      return (await import("./dictionaries/zh-CN")).default;
    default:
      return (await import("./dictionaries/en")).default;
  }
}
