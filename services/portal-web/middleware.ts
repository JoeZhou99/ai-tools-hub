// Edge middleware that gates the authenticated routes. We don't decode the
// JWT here — verifying HS256 in the edge runtime would require shipping
// SESSION_SECRET to the client bundle. Cookie presence + non-empty is a
// fast-enough heuristic; the API layer is the actual source of truth and
// returns 401 if the token is forged, expired, or revoked.
//
// On 401 from any client-side API call the SWR layer kicks the user back
// to /login; this middleware just covers the common case where someone
// pastes a deep-link URL into a fresh browser tab.

import { type NextRequest, NextResponse } from "next/server";

// Routes that demand a session. /login, /auth/*, /api/* and the public
// catalog are intentionally not listed.
//
// /publish is intentionally *not* protected: the page is CLI reference docs
// (commands, approval flow, recent packages) that anyone should be able to
// read. There is no web-side action that requires a session there.
const PROTECTED_PREFIXES = [
  "/subscriptions",
  "/approvals",
  "/settings",
  "/cli/authorize",
];

const TOKEN_COOKIE = "portal-token";

export function middleware(req: NextRequest) {
  const { pathname, search } = req.nextUrl;

  const protectedRoute = PROTECTED_PREFIXES.some(
    (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
  );
  if (!protectedRoute) return NextResponse.next();

  const token = req.cookies.get(TOKEN_COOKIE)?.value;
  if (token) return NextResponse.next();

  const next = pathname + search;
  const loginURL = new URL("/login", req.url);
  loginURL.searchParams.set("next", next);
  return NextResponse.redirect(loginURL);
}

// Static assets and API routes opt out via this matcher. Anything else gets
// inspected so adding a new protected page is just a PROTECTED_PREFIXES edit.
export const config = {
  matcher: ["/((?!_next|api|favicon.ico|robots.txt).*)"],
};
