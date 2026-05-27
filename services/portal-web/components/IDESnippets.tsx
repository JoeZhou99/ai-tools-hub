"use client";

import { Card, Pill, SectionLabel } from "@/components/ui";
import { type FlavorBlock, type IDEFlavor, buildAllFlavors } from "@/lib/manifestSnippets";
import { useState } from "react";

interface Props {
  manifest: Record<string, unknown>;
  fallbackName: string;
  // Localized strings supplied by the server component (we don't import the
  // dictionary directly so this stays a leaf client component).
  labels: {
    eyebrow: string;
    intro: string;
    copy: string;
    copied: string;
    notMcp: string;
  };
}

const FLAVOR_LABELS: Record<IDEFlavor, string> = {
  claude: "Claude Code",
  cursor: "Cursor",
  vscode: "VS Code",
};

export function IDESnippets({ manifest, fallbackName, labels }: Props) {
  const blocks = buildAllFlavors(manifest, fallbackName);
  const [active, setActive] = useState<IDEFlavor>("claude");
  const [copiedFlavor, setCopiedFlavor] = useState<IDEFlavor | null>(null);

  if (!blocks) {
    return (
      <section className="mt-10">
        <SectionLabel>{labels.eyebrow}</SectionLabel>
        <Card className="mt-3 p-4">
          <p className="text-small text-[color:var(--color-fg-muted)]">{labels.notMcp}</p>
        </Card>
      </section>
    );
  }

  const current = blocks.find((b) => b.flavor === active) ?? blocks[0];

  const copy = async (block: FlavorBlock) => {
    try {
      await navigator.clipboard.writeText(block.body);
      setCopiedFlavor(block.flavor);
      setTimeout(() => setCopiedFlavor((f) => (f === block.flavor ? null : f)), 1500);
    } catch {
      /* clipboard not available — leave the user to select manually */
    }
  };

  return (
    <section className="mt-10">
      <div className="flex items-baseline justify-between">
        <SectionLabel>{labels.eyebrow}</SectionLabel>
      </div>
      <p className="mt-2 text-small text-[color:var(--color-fg-muted)]">{labels.intro}</p>

      <div className="mt-3 flex items-center gap-1">
        {blocks.map((b) => (
          <button
            key={b.flavor}
            type="button"
            onClick={() => setActive(b.flavor)}
            className={`pill cursor-pointer ${
              b.flavor === active
                ? "border-[color:var(--color-accent)]/40 text-[color:var(--color-accent-hover)]"
                : ""
            }`}
          >
            {FLAVOR_LABELS[b.flavor]}
          </button>
        ))}
      </div>

      <Card className="mt-3 overflow-hidden">
        <div className="flex items-center justify-between border-b border-[color:var(--color-border-subtle)] px-4 py-2.5">
          <span
            className="text-mono text-[color:var(--color-fg-muted)]"
            style={{ fontSize: "12px" }}
          >
            {current.filename}
          </span>
          <div className="flex items-center gap-2">
            <Pill>{FLAVOR_LABELS[current.flavor]}</Pill>
            <button
              type="button"
              onClick={() => copy(current)}
              className="btn-ghost cursor-pointer"
              style={{ fontSize: "12px" }}
            >
              {copiedFlavor === current.flavor ? labels.copied : labels.copy}
            </button>
          </div>
        </div>
        <pre
          className="overflow-x-auto px-4 py-3 text-mono text-[color:var(--color-fg-primary)]"
          style={{ fontSize: "12px", lineHeight: 1.55 }}
        >
          {current.body}
        </pre>
      </Card>
    </section>
  );
}
