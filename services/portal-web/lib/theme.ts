// Server-side theme: cookie → theme.
//
// This module is server-only (it imports `next/headers`). Anything a client
// component needs lives in `./theme-shared.ts`.

import { cookies } from "next/headers";
import { DEFAULT_THEME, THEME_COOKIE, isTheme } from "./theme-shared";

export { DEFAULT_THEME, SUPPORTED_THEMES, THEME_COOKIE, isTheme } from "./theme-shared";
export type { Theme } from "./theme-shared";

export async function getTheme() {
  const cookieStore = await cookies();
  const fromCookie = cookieStore.get(THEME_COOKIE)?.value;
  if (isTheme(fromCookie)) return fromCookie;
  return DEFAULT_THEME;
}
