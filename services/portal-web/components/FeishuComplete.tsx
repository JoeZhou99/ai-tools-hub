// Client-only landing component for the Feishu OAuth bounce. portal-api
// redirects to /auth/feishu/complete with either:
//
//   ?token=...&user_id=...&email=...&name=...&avatar_url=...&is_admin=1&next=/somewhere
//   ?error=<reason>
//
// We transfer the session token into cookies on portal-web's origin (the
// same shape the dev login uses) and then navigate. Doing this in JS rather
// than in a server component keeps the cookie write logic in one place
// (`setAuthCookies`) and matches what LoginForm already does.

"use client";

import { setAuthCookies } from "@/lib/auth-client";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

interface Props {
  completingLabel: string;
  failedLabel: string;
  successLabel: string;
}

export function FeishuComplete({ completingLabel, failedLabel, successLabel }: Props) {
  const router = useRouter();
  const [phase, setPhase] = useState<"working" | "error" | "done">("working");
  const [errorDetail, setErrorDetail] = useState<string>("");

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const err = params.get("error");
    if (err) {
      setErrorDetail(err);
      setPhase("error");
      return;
    }
    const token = params.get("token");
    const userId = params.get("user_id");
    const email = params.get("email");
    const next = params.get("next") || "/";
    if (!token || !userId || !email) {
      setErrorDetail("missing_token");
      setPhase("error");
      return;
    }
    setAuthCookies(token, {
      user_id: userId,
      email,
      display_name: params.get("name") ?? undefined,
      avatar_url: params.get("avatar_url") ?? undefined,
      is_admin: params.get("is_admin") === "1",
    });
    // Scrub the token out of browser history before navigating — referer
    // leaks to the next page should not include credentials.
    window.history.replaceState({}, "", "/auth/feishu/complete");
    setPhase("done");
    router.replace(next.startsWith("/") ? next : "/");
    router.refresh();
  }, [router]);

  if (phase === "error") {
    return (
      <div className="flex flex-col gap-3">
        <p className="text-body text-[color:var(--color-status-error,#ef4444)]">{failedLabel}</p>
        {errorDetail && (
          <p
            className="text-caption text-[color:var(--color-fg-muted)]"
            style={{ fontFamily: "var(--font-mono)" }}
          >
            {errorDetail}
          </p>
        )}
        <a href="/login" className="btn-ghost cursor-pointer w-fit mt-2">
          ← back
        </a>
      </div>
    );
  }
  if (phase === "done") {
    return <p className="text-body text-[color:var(--color-status-success)]">{successLabel}</p>;
  }
  return <p className="text-body text-[color:var(--color-fg-muted)]">{completingLabel}</p>;
}
