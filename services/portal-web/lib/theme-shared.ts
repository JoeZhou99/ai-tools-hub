// Client-safe theme primitives — no `next/headers`.
//
// The ThemeSwitcher (a client component) reaches for these constants but
// must never see the server-only resolver in `./theme.ts`.

export const THEME_COOKIE = "portal-theme";

export const SUPPORTED_THEMES = ["dark", "light"] as const;
export type Theme = (typeof SUPPORTED_THEMES)[number];
export const DEFAULT_THEME: Theme = "dark";

export function isTheme(value: string | undefined | null): value is Theme {
  return !!value && (SUPPORTED_THEMES as readonly string[]).includes(value);
}
