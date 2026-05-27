// Server-side auth helpers. Reads session state from cookies set during
// login. The single source of truth for "who is this request" — pages and
// layouts call these helpers in render and decide what to show.

import { cookies } from "next/headers";

export const TOKEN_COOKIE = "portal-token";
export const USER_COOKIE = "portal-user";

// SessionUser is the shape we mirror into the user cookie at login time so
// the topbar can render avatar/name without a server round-trip per nav.
// is_admin gates admin-only chrome only; the API double-checks via the JWT
// claim, so a doctored cookie can't actually grant privilege.
export interface SessionUser {
  user_id: string;
  email: string;
  display_name?: string;
  avatar_url?: string;
  is_admin?: boolean;
}

export async function getSessionToken(): Promise<string | null> {
  const cookieStore = await cookies();
  return cookieStore.get(TOKEN_COOKIE)?.value ?? null;
}

export async function isLoggedIn(): Promise<boolean> {
  return (await getSessionToken()) !== null;
}

export async function getCurrentUser(): Promise<SessionUser | null> {
  const cookieStore = await cookies();
  const raw = cookieStore.get(USER_COOKIE)?.value;
  if (!raw) return null;
  try {
    return JSON.parse(decodeURIComponent(raw)) as SessionUser;
  } catch {
    return null;
  }
}
