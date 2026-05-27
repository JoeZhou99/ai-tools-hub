// User menu in the top bar: avatar (or initials), display name, dropdown
// with email, admin badge if applicable, settings link, and sign out.
//
// Client component because it manages dropdown state and needs to wipe
// cookies on logout. Server-side `AppShell` passes the SessionUser; we
// don't fetch from /auth/me on every page nav.

"use client";

import { type ClientSessionUser, clearAuthCookies } from "@/lib/auth-client";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";

interface Props {
  user: ClientSessionUser;
  labels: {
    signOut: string;
    adminBadge: string;
    settings: string;
  };
}

export function UserMenu({ user, labels }: Props) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  // Close on outside click and Escape — matches keyboard expectations
  // (Escape closes any "transient surface" per WAI-ARIA APG).
  useEffect(() => {
    if (!open) return;
    function onDown(e: MouseEvent) {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    window.addEventListener("mousedown", onDown);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("mousedown", onDown);
      window.removeEventListener("keydown", onKey);
    };
  }, [open]);

  async function handleLogout() {
    // Best-effort server-side revoke. We don't wait long — even if the
    // refresh-token wipe fails, the local cookie clear is what matters
    // for this session.
    try {
      await fetch("/api/portal/auth/logout", {
        method: "POST",
        credentials: "include",
        cache: "no-store",
      });
    } catch {
      // Ignore — we still proceed with local logout below.
    }
    clearAuthCookies();
    // Hard reload to /login so server components re-render without
    // stale session state.
    window.location.assign("/login");
  }

  const displayName = user.display_name || user.email;
  const initials = initialsFor(displayName);

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex items-center gap-2 rounded-md px-1.5 py-1 hover:bg-[color:var(--color-overlay-subtle)] cursor-pointer transition-colors"
        aria-haspopup="menu"
        aria-expanded={open}
      >
        <Avatar src={user.avatar_url} initials={initials} />
        <span
          className="hidden md:inline text-[color:var(--color-fg-secondary)]"
          style={{ fontSize: "13px", fontWeight: 510 }}
        >
          {displayName}
        </span>
        <Chevron />
      </button>

      {open && (
        <div
          role="menu"
          className="absolute right-0 top-[calc(100%+6px)] z-30 min-w-[240px] rounded-lg shadow-lg overflow-hidden"
          style={{
            background: "var(--color-bg-panel)",
            border: "1px solid var(--color-border-default)",
          }}
        >
          <div
            className="px-4 py-3 flex items-center gap-3"
            style={{ borderBottom: "1px solid var(--color-border-subtle)" }}
          >
            <Avatar src={user.avatar_url} initials={initials} size={36} />
            <div className="flex flex-col min-w-0">
              <span
                className="text-[color:var(--color-fg-primary)] truncate"
                style={{ fontSize: "13px", fontWeight: 510 }}
              >
                {displayName}
              </span>
              <span
                className="text-[color:var(--color-fg-muted)] truncate"
                style={{ fontSize: "12px" }}
              >
                {user.email}
              </span>
              {user.is_admin && (
                <span
                  className="mt-1 inline-block text-[color:var(--color-accent-hover)] uppercase"
                  style={{ fontSize: "10px", fontWeight: 600, letterSpacing: "0.08em" }}
                >
                  {labels.adminBadge}
                </span>
              )}
            </div>
          </div>
          <div className="py-1">
            <Link
              href="/settings"
              role="menuitem"
              onClick={() => setOpen(false)}
              className="block px-4 py-2 text-[color:var(--color-fg-secondary)] hover:bg-[color:var(--color-overlay-subtle)] hover:text-[color:var(--color-fg-primary)] transition-colors"
              style={{ fontSize: "13px" }}
            >
              {labels.settings}
            </Link>
            <button
              type="button"
              role="menuitem"
              onClick={handleLogout}
              className="block w-full text-left px-4 py-2 text-[color:var(--color-fg-secondary)] hover:bg-[color:var(--color-overlay-subtle)] hover:text-[color:var(--color-fg-primary)] cursor-pointer transition-colors"
              style={{ fontSize: "13px" }}
            >
              {labels.signOut}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

function Avatar({
  src,
  initials,
  size = 24,
}: {
  src?: string;
  initials: string;
  size?: number;
}) {
  if (src) {
    // Feishu avatar URLs are signed-CDN style with no width restrictions;
    // render them as a plain img to avoid running next/image's loader on
    // every URL change. Failed loads silently fall through to initials via
    // an onError handler.
    return (
      <img
        src={src}
        alt=""
        width={size}
        height={size}
        className="rounded-full object-cover"
        style={{ width: size, height: size }}
        onError={(e) => {
          (e.currentTarget as HTMLImageElement).style.display = "none";
        }}
      />
    );
  }
  return (
    <span
      className="inline-flex items-center justify-center rounded-full"
      style={{
        width: size,
        height: size,
        background: "var(--color-overlay-subtle)",
        color: "var(--color-fg-secondary)",
        fontSize: Math.max(10, Math.floor(size * 0.42)),
        fontWeight: 600,
      }}
      aria-hidden="true"
    >
      {initials}
    </span>
  );
}

function Chevron() {
  return (
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path
        d="M3 4.5L6 7.5L9 4.5"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
        opacity="0.6"
      />
    </svg>
  );
}

function initialsFor(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "?";
  // For Latin-ish names use first letter of first two words; for CJK
  // (where there's no space) just take the first character — that's the
  // surname in Chinese names and the most identifying glyph.
  const parts = trimmed.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  // Use Array.from to handle surrogate pairs correctly.
  const chars = Array.from(trimmed);
  return chars.slice(0, 1).join("").toUpperCase();
}
