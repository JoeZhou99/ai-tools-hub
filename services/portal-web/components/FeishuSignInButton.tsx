// Renders the "Sign in with Feishu" entry point. Plain anchor — the kickoff
// is a regular browser navigation so the OAuth state cookie planted by
// portal-api is on the same origin path as the eventual callback.
//
// The `?next=` query is forwarded from the current URL when present so a
// deep-linked user lands back where they tried to go.

"use client";

import { useEffect, useState } from "react";

interface Props {
  label: string;
}

export function FeishuSignInButton({ label }: Props) {
  const [href, setHref] = useState("/api/portal/auth/feishu/login");

  useEffect(() => {
    // Capture `?next=` (or fall back to the current pathname when the user
    // came in via a different entry point and we want to land them at /).
    const url = new URL(window.location.href);
    const next = url.searchParams.get("next");
    if (next && next.startsWith("/")) {
      setHref(`/api/portal/auth/feishu/login?next=${encodeURIComponent(next)}`);
    }
  }, []);

  return (
    <a
      href={href}
      className="btn-primary cursor-pointer inline-flex items-center gap-2 justify-center"
    >
      <FeishuMark />
      <span>{label}</span>
    </a>
  );
}

function FeishuMark() {
  // Stylized "F" rather than the official Feishu logo — keeps us off any
  // brand-asset licensing path while still reading as a Feishu CTA.
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
      <rect x="1.5" y="1.5" width="13" height="13" rx="3" fill="currentColor" opacity="0.18" />
      <path
        d="M5.5 4.5h5.2M5.5 8h4M5.5 4.5V12"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
      />
    </svg>
  );
}
