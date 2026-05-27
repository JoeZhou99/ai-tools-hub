// Small set of reusable atoms, all transcribed from DESIGN.md.
// We intentionally do *not* pull a component library — the brief says
// "ultra-minimal", and Linear's vocabulary is so tight that hand-rolling
// these primitives keeps us honest.

import type { AnchorHTMLAttributes, HTMLAttributes, ReactNode } from "react";

type DivProps = HTMLAttributes<HTMLDivElement>;

export function Card({ className = "", hover = false, ...rest }: DivProps & { hover?: boolean }) {
  return (
    <div className={`card ${hover ? "card-hover transition-colors" : ""} ${className}`} {...rest} />
  );
}

export function Pill({
  children,
  tone = "neutral",
  className = "",
}: {
  children: ReactNode;
  tone?: "neutral" | "accent" | "success";
  className?: string;
}) {
  // Brand indigo is reserved for interactive/CTA elements only — DESIGN.md §7.
  // The "accent" pill is a deliberate exception used to *highlight* primary
  // package kinds (MCP / Skill) which the user navigates by.
  const toneClass =
    tone === "accent"
      ? "border-[color:var(--color-accent)]/40 text-[color:var(--color-accent-hover)]"
      : tone === "success"
        ? "border-[color:var(--color-status-success)]/40 text-[color:var(--color-status-success)]"
        : "";
  return <span className={`pill ${toneClass} ${className}`}>{children}</span>;
}

export function Badge({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return <span className={`badge ${className}`}>{children}</span>;
}

export function Button({
  variant = "ghost",
  className = "",
  ...rest
}: HTMLAttributes<HTMLButtonElement> & {
  variant?: "ghost" | "primary";
  type?: "button" | "submit" | "reset";
  disabled?: boolean;
}) {
  return (
    <button
      type={(rest as { type?: "button" | "submit" | "reset" }).type ?? "button"}
      className={`${variant === "primary" ? "btn-primary" : "btn-ghost"} cursor-pointer ${className}`}
      {...(rest as object)}
    />
  );
}

export function LinkButton({
  variant = "ghost",
  className = "",
  ...rest
}: AnchorHTMLAttributes<HTMLAnchorElement> & {
  variant?: "ghost" | "primary";
}) {
  return (
    <a
      className={`inline-flex items-center justify-center ${
        variant === "primary" ? "btn-primary" : "btn-ghost"
      } ${className}`}
      {...rest}
    />
  );
}

export function Code({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <code
      className={`text-mono inline-block px-1.5 py-0.5 rounded-sm border border-[color:var(--color-border-subtle)] bg-[color:var(--color-overlay-faint)] text-[color:var(--color-fg-secondary)] ${className}`}
    >
      {children}
    </code>
  );
}

export function MutedText({
  children,
  className = "",
  style,
}: {
  children: ReactNode;
  className?: string;
  style?: React.CSSProperties;
}) {
  return (
    <span className={`text-[color:var(--color-fg-muted)] ${className}`} style={style}>
      {children}
    </span>
  );
}

// Section header — small caps muted label above a heading. Used as
// a wayfinder in catalog and detail views.
export function SectionLabel({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={`text-[10px] font-medium uppercase tracking-[0.12em] text-[color:var(--color-fg-subtle)] ${className}`}
      style={{ fontWeight: 510 }}
    >
      {children}
    </div>
  );
}

// A horizontal rule done the Linear way — the line only just barely exists.
export function Divider({ className = "" }: { className?: string }) {
  return <div className={`h-px bg-[color:var(--color-border-subtle)] ${className}`} />;
}
