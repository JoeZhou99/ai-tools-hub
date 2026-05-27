"use client";

// CopyInstallButton renders a "copy install command" button that puts
// `kai install <ref>@<semver>` on the clipboard. We separated it from
// the server-rendered detail page header because clipboard access
// requires client JS; the previous incarnation was a <Link href="#install">
// that just scrolled the page, which silently lied about what the
// button did.

import { useState } from "react";

interface Props {
  // packageRef instead of `ref` — React treats `ref` as a reserved prop
  // that doesn't reach user components, so passing the string fails at
  // runtime in server-component callers.
  packageRef: string; // e.g. "mcp/qa/kai-e2e-probe"
  semver: string;     // optional — empty string omits the @<semver> suffix
  label: string;
  copiedLabel: string;
}

export function CopyInstallButton({ packageRef, semver, label, copiedLabel }: Props) {
  const [copied, setCopied] = useState(false);
  const cmd = `kai install ${packageRef}${semver ? "@" + semver : ""}`;
  const onClick = async () => {
    try {
      await navigator.clipboard.writeText(cmd);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // Clipboard write can fail when the page isn't focused (e.g. when
      // the user hits the button via a screenshot tool or dev console
      // remote). Failing silently is better than throwing — the user
      // can copy the visible <pre> below by hand.
    }
  };
  return (
    <button type="button" className="btn-ghost cursor-pointer" onClick={onClick}>
      {copied ? copiedLabel : label}
    </button>
  );
}
