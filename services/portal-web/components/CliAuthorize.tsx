// User-facing confirmation for `kai login` device-flow binding. Shows the
// 8-char user_code that the CLI displayed, asks the user to verify it
// matches before pressing "Authorize". On confirmation, POSTs to
// /auth/device/bind which marks the device_code as bound to this session.
// The CLI's poll then exchanges device_code → JWT.

"use client";

import { getTokenFromCookie } from "@/lib/auth-client";
import { useState } from "react";

interface Dict {
  eyebrow: string;
  title: string;
  intro: string;
  signedInAs: string;
  codeLabel: string;
  authorizeButton: string;
  authorizing: string;
  success: string;
  successHint: string;
  errorGeneric: string;
  cancel: string;
}

interface Props {
  deviceCode: string;
  userCode: string;
  userEmail: string;
  displayName: string;
  dict: Dict;
}

export function CliAuthorize({ deviceCode, userCode, userEmail, displayName, dict }: Props) {
  const [phase, setPhase] = useState<"idle" | "working" | "done" | "error">("idle");
  const [errorMsg, setErrorMsg] = useState("");

  async function authorize() {
    setPhase("working");
    setErrorMsg("");
    try {
      const token = getTokenFromCookie();
      if (!token) throw new Error("no_session");
      const res = await fetch("/api/portal/auth/device/bind", {
        method: "POST",
        credentials: "include",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({ device_code: deviceCode, user_code: userCode }),
      });
      if (!res.ok) {
        const body = await res.text();
        throw new Error(body || `http_${res.status}`);
      }
      setPhase("done");
    } catch (e) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
      setPhase("error");
    }
  }

  if (phase === "done") {
    return (
      <div className="flex flex-col gap-3">
        <p className="text-body text-[color:var(--color-status-success)]">{dict.success}</p>
        <p className="text-small text-[color:var(--color-fg-muted)]">{dict.successHint}</p>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <span className="text-caption text-[color:var(--color-fg-subtle)]">{dict.signedInAs}</span>
        <span
          className="text-[color:var(--color-fg-primary)]"
          style={{ fontSize: "13px", fontWeight: 510 }}
        >
          {displayName}
        </span>
        <span className="text-caption text-[color:var(--color-fg-muted)]">{userEmail}</span>
      </div>

      <div className="flex flex-col gap-2">
        <span className="text-caption text-[color:var(--color-fg-subtle)]">{dict.codeLabel}</span>
        <code
          className="block px-4 py-3 rounded-md text-center tracking-[0.25em]"
          style={{
            background: "var(--color-overlay-faint)",
            border: "1px solid var(--color-border-default)",
            fontFamily: "var(--font-mono)",
            fontSize: "20px",
            fontWeight: 600,
            color: "var(--color-fg-primary)",
          }}
        >
          {userCode}
        </code>
      </div>

      {phase === "error" && (
        <p className="text-small text-[color:var(--color-status-error,#ef4444)]">
          {dict.errorGeneric}
          <span
            className="block mt-1 text-[color:var(--color-fg-muted)]"
            style={{ fontFamily: "var(--font-mono)", fontSize: "11px" }}
          >
            {errorMsg}
          </span>
        </p>
      )}

      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={authorize}
          disabled={phase === "working"}
          className="btn-primary cursor-pointer"
        >
          {phase === "working" ? dict.authorizing : dict.authorizeButton}
        </button>
        <a href="/" className="btn-ghost cursor-pointer">
          {dict.cancel}
        </a>
      </div>
    </div>
  );
}
