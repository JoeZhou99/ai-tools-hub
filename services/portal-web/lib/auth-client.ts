// Client-side auth helpers. Compatible with "use client" components — no
// next/headers import. Cookie values are shared with the server-side
// helpers in auth.ts (TOKEN_COOKIE / USER_COOKIE).

const TOKEN_COOKIE = "portal-token";
const USER_COOKIE = "portal-user";

export interface ClientSessionUser {
  user_id: string;
  email: string;
  display_name?: string;
  avatar_url?: string;
  is_admin?: boolean;
}

// MAX_AGE matches the server-side JWT TTL (1h). When the cookie expires
// the silent-refresh path renews it; if that fails the 401-interceptor
// kicks the user to /login.
const MAX_AGE = 60 * 60;

export function setAuthCookies(token: string, user: ClientSessionUser) {
  document.cookie = `${TOKEN_COOKIE}=${token}; path=/; max-age=${MAX_AGE}; SameSite=Lax`;
  const payload = encodeURIComponent(JSON.stringify(user));
  document.cookie = `${USER_COOKIE}=${payload}; path=/; max-age=${MAX_AGE}; SameSite=Lax`;
}

export function clearAuthCookies() {
  document.cookie = `${TOKEN_COOKIE}=; path=/; max-age=0`;
  document.cookie = `${USER_COOKIE}=; path=/; max-age=0`;
}

export function getTokenFromCookie(): string | null {
  const match = document.cookie.match(new RegExp(`${TOKEN_COOKIE}=([^;]+)`));
  return match ? match[1] : null;
}

export function getUserFromCookie(): ClientSessionUser | null {
  const match = document.cookie.match(new RegExp(`${USER_COOKIE}=([^;]+)`));
  if (!match) return null;
  try {
    return JSON.parse(decodeURIComponent(match[1])) as ClientSessionUser;
  } catch {
    return null;
  }
}
