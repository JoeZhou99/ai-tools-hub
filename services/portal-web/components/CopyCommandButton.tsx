"use client";

// Generic copy-to-clipboard button for inline command snippets.
// Separate from CopyInstallButton (which builds `kai install <ref>`)
// because the install-kai section copies a literal multi-line curl
// pipeline rather than a templated package ref.

import { useState } from "react";

interface Props {
  command: string;
  label: string;
  copiedLabel: string;
  className?: string;
}

export function CopyCommandButton({ command, label, copiedLabel, className = "" }: Props) {
  const [copied, setCopied] = useState(false);
  const onClick = async () => {
    try {
      await navigator.clipboard.writeText(command);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // Clipboard write requires page focus — fall through silently;
      // the command is always visible in the adjacent <pre>.
    }
  };
  return (
    <button
      type="button"
      onClick={onClick}
      className={`inline-flex items-center gap-1.5 cursor-pointer rounded-sm border border-[color:var(--color-border-subtle)] bg-[color:var(--color-overlay-faint)] hover:bg-[color:var(--color-overlay-soft)] px-2.5 py-1 text-[11px] uppercase tracking-[0.08em] text-[color:var(--color-fg-secondary)] transition-colors ${className}`}
      aria-label={copied ? copiedLabel : label}
    >
      {copied ? (
        <svg
          aria-hidden
          width="12"
          height="12"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2.4"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <polyline points="20 6 9 17 4 12" />
        </svg>
      ) : (
        <svg
          aria-hidden
          width="12"
          height="12"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <rect x="9" y="9" width="13" height="13" rx="2" />
          <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
        </svg>
      )}
      <span>{copied ? copiedLabel : label}</span>
    </button>
  );
}
