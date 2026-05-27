"use client";

import { setAuthCookies } from "@/lib/auth-client";
import { useRouter } from "next/navigation";
import { useState } from "react";

interface Props {
  dict: {
    emailLabel: string;
    emailPlaceholder: string;
    displayNameLabel: string;
    displayNamePlaceholder: string;
    submitButton: string;
    signingIn: string;
    successMessage: string;
    errorGeneric: string;
    devModeHint: string;
  };
}

export function LoginForm({ dict }: Props) {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      // Step 1: request device code
      const codeRes = await fetch("/api/portal/auth/device/code", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, name: name || email.split("@")[0] }),
      });
      if (!codeRes.ok) throw new Error("device code request failed");
      const { device_code } = await codeRes.json();

      // Step 2: exchange for token (dev mode returns immediately)
      const tokenRes = await fetch("/api/portal/auth/device/token", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ device_code }),
      });
      if (!tokenRes.ok) throw new Error("token exchange failed");
      const { access_token, user_id } = await tokenRes.json();

      setAuthCookies(access_token, { user_id, email });
      setDone(true);
      setTimeout(() => router.push("/"), 600);
      router.refresh();
    } catch {
      setError(dict.errorGeneric);
    } finally {
      setBusy(false);
    }
  }

  if (done) {
    return (
      <p className="text-body text-[color:var(--color-status-success)]">{dict.successMessage}</p>
    );
  }

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-4">
      <p className="text-small text-[color:var(--color-fg-muted)]">{dict.devModeHint}</p>

      <label className="flex flex-col gap-1.5">
        <span className="text-caption text-[color:var(--color-fg-secondary)]">
          {dict.emailLabel}
        </span>
        <input
          type="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          placeholder={dict.emailPlaceholder}
          className="input"
        />
      </label>

      <label className="flex flex-col gap-1.5">
        <span className="text-caption text-[color:var(--color-fg-secondary)]">
          {dict.displayNameLabel}
        </span>
        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder={dict.displayNamePlaceholder}
          className="input"
        />
      </label>

      {error && (
        <p className="text-small text-[color:var(--color-status-error,#ef4444)]">{error}</p>
      )}

      <button type="submit" disabled={busy} className="btn-primary cursor-pointer w-fit">
        {busy ? dict.signingIn : dict.submitButton}
      </button>
    </form>
  );
}
