"use client";

// SubscribeButton subscribes the current user to this package via the
// portal-api me/subscriptions endpoint. Hits the "any" IDE (kai sync
// fans out at apply time), since a detail-page click is the lowest-
// commitment way to express interest — the user can refine the IDE
// list later from /subscriptions.

import { authedDelete, authedPut, listMySubscriptions } from "@/lib/api";
import { getTokenFromCookie } from "@/lib/auth-client";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

interface Props {
  pkg: { kind: string; namespace: string; name: string };
  loggedIn: boolean;
  labels: {
    subscribe: string;        // "订阅"
    subscribed: string;       // "已订阅"
    subscribing: string;      // "订阅中…"
    unsubscribe: string;      // "取消订阅"
    loginToSubscribe: string; // "登录后订阅"
  };
}

export function SubscribeButton({ pkg, loggedIn, labels }: Props) {
  const router = useRouter();
  const [isSubscribed, setIsSubscribed] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);

  // Initial state: ask portal-api whether this user has any subscription
  // row for this package. We don't pass user_id around; the cookie token
  // carries the identity. Null = still loading.
  useEffect(() => {
    if (!loggedIn) {
      setIsSubscribed(false);
      return;
    }
    const token = getTokenFromCookie();
    if (!token) {
      setIsSubscribed(false);
      return;
    }
    listMySubscriptions(token)
      .then((subs) => {
        const has = subs.some(
          (s) => s.kind === pkg.kind && s.namespace === pkg.namespace && s.name === pkg.name,
        );
        setIsSubscribed(has);
      })
      .catch(() => setIsSubscribed(false));
  }, [loggedIn, pkg.kind, pkg.namespace, pkg.name]);

  const onClick = async () => {
    if (!loggedIn) {
      router.push(
        `/login?next=${encodeURIComponent(
          `/packages/${pkg.kind}/${pkg.namespace}/${pkg.name}`,
        )}`,
      );
      return;
    }
    const token = getTokenFromCookie();
    if (!token) return;
    setBusy(true);
    try {
      // Toggle. The CLI / subscriptions page can refine IDE selection;
      // here we just record interest at the "any" granularity.
      const path = `/me/subscriptions/${pkg.kind}/${pkg.namespace}/${pkg.name}?ide=any`;
      if (isSubscribed) {
        await authedDelete(path, token);
        setIsSubscribed(false);
      } else {
        await authedPut(path, token);
        setIsSubscribed(true);
      }
    } catch {
      // best-effort UI — if the request fails the state stays as-was;
      // the next page refresh will reflect server reality.
    } finally {
      setBusy(false);
    }
  };

  const label = !loggedIn
    ? labels.loginToSubscribe
    : busy
      ? labels.subscribing
      : isSubscribed
        ? labels.unsubscribe
        : labels.subscribe;

  return (
    <button
      type="button"
      className={isSubscribed ? "btn-ghost cursor-pointer" : "btn-primary cursor-pointer"}
      disabled={busy || isSubscribed === null}
      onClick={onClick}
    >
      {label}
    </button>
  );
}
