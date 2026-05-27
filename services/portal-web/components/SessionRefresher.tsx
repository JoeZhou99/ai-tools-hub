// Mounted once in the root layout. Two jobs:
//
//   1. Silent refresh: when the JWT is within ~5 minutes of expiring, call
//      /auth/refresh in the background and write the new token back to the
//      cookie. Same shape as the original login response so the rest of
//      the app doesn't care.
//
//   2. 401 interceptor: monkey-patch fetch so any 401 from our portal
//      proxy redirects the user to /login?next=<current path>. Without
//      this, a stale-cookie nav lands on a half-broken page instead of
//      the login screen.
//
// We deliberately stay simple: no SWR, no react-query, no service worker.
// The whole point is "extend the session quietly OR send the user to
// login" — that's a 30-line problem.

"use client";

import {
  clearAuthCookies,
  getTokenFromCookie,
  getUserFromCookie,
  setAuthCookies,
} from "@/lib/auth-client";
import { useEffect } from "react";

const REFRESH_THRESHOLD_MS = 5 * 60 * 1000; // refresh when <5min left
const CHECK_INTERVAL_MS = 60 * 1000; // poll JWT expiry once a minute

export function SessionRefresher() {
  useEffect(() => {
    let cancelled = false;

    async function tryRefresh() {
      const token = getTokenFromCookie();
      if (!token) return;
      const expMs = jwtExpMs(token);
      if (expMs === null) return;
      const msLeft = expMs - Date.now();
      if (msLeft > REFRESH_THRESHOLD_MS) return;

      try {
        const res = await fetch("/api/portal/auth/refresh", {
          method: "POST",
          credentials: "include",
          cache: "no-store",
          headers: { Authorization: `Bearer ${token}` },
        });
        if (!res.ok) return; // 401 here means refresh-token is gone too; let the 401 path handle nav
        const data = await res.json();
        const existing = getUserFromCookie();
        if (cancelled || !data.access_token) return;
        setAuthCookies(data.access_token, {
          user_id: data.user_id,
          email: data.email,
          display_name: existing?.display_name,
          avatar_url: existing?.avatar_url,
          is_admin: existing?.is_admin,
        });
      } catch {
        // Network blip — try again next tick.
      }
    }

    // Run once on mount (handles "user opens a 50-min-stale tab" case),
    // then on a timer. We don't use Page Visibility API; the cost of a
    // single fetch is negligible.
    void tryRefresh();
    const id = setInterval(tryRefresh, CHECK_INTERVAL_MS);

    // Install the 401 interceptor exactly once per page.
    if (!(globalThis as Record<string, unknown>).__portalFetchPatched) {
      const original = globalThis.fetch.bind(globalThis);
      globalThis.fetch = async (input, init) => {
        const res = await original(input, init);
        if (res.status === 401 && isPortalRequest(input)) {
          clearAuthCookies();
          const next = encodeURIComponent(window.location.pathname + window.location.search);
          window.location.assign(`/login?next=${next}`);
        }
        return res;
      };
      (globalThis as Record<string, unknown>).__portalFetchPatched = true;
    }

    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, []);

  return null;
}

// jwtExpMs decodes the JWT claim payload (no signature verify — that's the
// server's job). Returns null on any parse failure; the caller treats that
// as "don't refresh", which is the safe default.
function jwtExpMs(jwt: string): number | null {
  const parts = jwt.split(".");
  if (parts.length !== 3) return null;
  try {
    const payload = JSON.parse(atob(parts[1].replace(/-/g, "+").replace(/_/g, "/")));
    if (typeof payload.exp !== "number") return null;
    return payload.exp * 1000;
  } catch {
    return null;
  }
}

function isPortalRequest(input: RequestInfo | URL): boolean {
  const url =
    typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
  // Only intercept requests aimed at our own proxy — third-party fetches
  // shouldn't trigger a forced redirect.
  return url.startsWith("/api/portal/") || url.includes("/api/portal/");
}
