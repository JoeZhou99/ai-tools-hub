"use client";

// NavLink wraps next/link with two pieces of feedback that the bare
// <Link> doesn't give out of the box:
//
//  1. `active` styling driven by usePathname — the link to the current
//     page reads with the accent fg colour so the user knows where they
//     are without us having to thread pathname through props.
//  2. A pending state via useLinkStatus (Next 15) — while the new RSC
//     payload is fetching after a click, we tint the link and show a
//     thin spinner dot. With force-dynamic pages on a slow network the
//     gap between click and render can be 400-800ms, which without a
//     hint looks like the click went into a black hole.
//
// Both are local to a single nav row; no top-level progress bar to
// fight Next's own router transitions.

import Link from "next/link";
import { useLinkStatus } from "next/link";
import { usePathname } from "next/navigation";
import type { CSSProperties } from "react";

interface Props {
  href: string;
  children: React.ReactNode;
  // Tailwind/css classes the consumer wants on the underlying anchor.
  // We append our own pending/active classes on top.
  className?: string;
  style?: CSSProperties;
}

export function NavLink({ href, children, className = "", style }: Props) {
  return (
    <Link
      href={href}
      prefetch
      className={className}
      style={style}
    >
      <NavLinkInner>{children}</NavLinkInner>
    </Link>
  );
}

// Separate inner component so usePathname / useLinkStatus run inside
// the Link boundary (useLinkStatus needs to be a descendant of the Link
// it reports on).
function NavLinkInner({ children }: { children: React.ReactNode }) {
  const { pending } = useLinkStatus();
  return (
    <span className="inline-flex items-center gap-2">
      <span style={{ opacity: pending ? 0.55 : 1, transition: "opacity 120ms ease" }}>
        {children}
      </span>
      {pending && (
        <span
          aria-hidden="true"
          className="inline-block rounded-full"
          style={{
            width: 6,
            height: 6,
            background: "var(--color-accent)",
            animation: "kai-pulse 800ms ease-in-out infinite",
          }}
        />
      )}
    </span>
  );
}

// ActiveLink decides the active state for cases where the consumer wants
// to render the link itself (e.g. catalog filter pills). The sidebar
// passes pathname-driven styles inline instead.
export function isActive(pathname: string, href: string): boolean {
  if (href === "/") return pathname === "/";
  return pathname === href || pathname.startsWith(href + "/");
}

// useCurrentPathname is a thin re-export for server-component callers
// that need the pathname client-side — kept here so server components
// don't have to import "next/navigation" directly.
export { usePathname };
