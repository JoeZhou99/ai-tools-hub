"use client";

// Renders the current user's subscriptions (table + unsubscribe). The "add a
// subscription" entry point lives on each package detail page — see
// SubscribeButton. Typing a kind/ns/name string by hand was the previous
// flow but it was error-prone and bypassed the same Subscribe button users
// would discover naturally while browsing.

import { type Subscription, authedDelete, listMySubscriptions } from "@/lib/api";
import { getTokenFromCookie } from "@/lib/auth-client";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";

interface Props {
  dict: {
    manageEyebrow: string;
    emptyState: string;
    emptyCta: string;
    colRef: string;
    colIde: string;
    colLatest: string;
    colSubscribed: string;
    unsubscribeButton: string;
    unsubscribing: string;
  };
}

export function SubscriptionManager({ dict }: Props) {
  const [subs, setSubs] = useState<Subscription[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Per-row unsubscribe busy state
  const [unsubBusy, setUnsubBusy] = useState<Set<string>>(new Set());

  const fetchSubs = useCallback(async () => {
    const token = getTokenFromCookie();
    if (!token) {
      setLoading(false);
      return;
    }
    try {
      const data = await listMySubscriptions(token);
      setSubs(data);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchSubs();
  }, [fetchSubs]);

  async function handleUnsubscribe(sub: Subscription) {
    const token = getTokenFromCookie();
    if (!token) return;
    const key = `${sub.kind}/${sub.namespace}/${sub.name}/${sub.ide}`;
    setUnsubBusy((prev) => new Set(prev).add(key));
    try {
      await authedDelete(
        `/me/subscriptions/${sub.kind}/${sub.namespace}/${sub.name}?ide=${sub.ide}`,
        token,
      );
      await fetchSubs();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Unsubscribe failed");
    } finally {
      setUnsubBusy((prev) => {
        const next = new Set(prev);
        next.delete(key);
        return next;
      });
    }
  }

  if (loading) {
    return <p className="text-small text-[color:var(--color-fg-muted)]">Loading…</p>;
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <div
          className="text-[10px] font-medium uppercase tracking-[0.12em] text-[color:var(--color-fg-subtle)] mb-3"
          style={{ fontWeight: 510 }}
        >
          {dict.manageEyebrow}
        </div>

        {subs.length === 0 ? (
          <div className="card p-6 max-w-2xl">
            <p className="text-small text-[color:var(--color-fg-muted)]">{dict.emptyState}</p>
            <Link
              href="/"
              className="mt-3 inline-block text-small text-[color:var(--color-accent)] hover:underline"
            >
              {dict.emptyCta}
            </Link>
          </div>
        ) : (
          <div className="card overflow-hidden">
            <table className="w-full text-left">
              <thead>
                <tr
                  className="border-b border-[color:var(--color-border-subtle)]"
                  style={{ fontSize: "12px", fontWeight: 510 }}
                >
                  <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">{dict.colRef}</th>
                  <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">{dict.colIde}</th>
                  <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">
                    {dict.colLatest}
                  </th>
                  <th className="px-4 py-2.5 text-[color:var(--color-fg-muted)]">
                    {dict.colSubscribed}
                  </th>
                  <th className="px-4 py-2.5" />
                </tr>
              </thead>
              <tbody>
                {subs.map((sub) => {
                  const key = `${sub.kind}/${sub.namespace}/${sub.name}/${sub.ide}`;
                  const isBusy = unsubBusy.has(key);
                  return (
                    <tr
                      key={key}
                      className="border-b border-[color:var(--color-border-subtle)] last:border-b-0 hover:bg-[color:var(--color-overlay-faint)] transition-colors"
                    >
                      <td
                        className="px-4 py-3 text-[color:var(--color-fg-secondary)]"
                        style={{
                          fontSize: "13px",
                          fontWeight: 510,
                          fontFamily: "var(--font-mono)",
                        }}
                      >
                        <Link
                          href={`/packages/${sub.kind}/${sub.namespace}/${sub.name}`}
                          className="hover:text-[color:var(--color-accent)]"
                        >
                          {sub.kind}/{sub.namespace}/{sub.name}
                        </Link>
                      </td>
                      <td
                        className="px-4 py-3 text-[color:var(--color-fg-muted)]"
                        style={{ fontSize: "13px" }}
                      >
                        {sub.ide}
                      </td>
                      <td
                        className="px-4 py-3 text-[color:var(--color-fg-muted)]"
                        style={{
                          fontSize: "13px",
                          fontFamily: "var(--font-mono)",
                        }}
                      >
                        {sub.latest_version || "—"}
                      </td>
                      <td
                        className="px-4 py-3 text-[color:var(--color-fg-muted)]"
                        style={{ fontSize: "13px" }}
                      >
                        {new Date(sub.subscribed_at).toLocaleDateString()}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => handleUnsubscribe(sub)}
                          className="btn-ghost cursor-pointer text-[12px]"
                        >
                          {isBusy ? dict.unsubscribing : dict.unsubscribeButton}
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        {error && (
          <p className="mt-3 text-small text-[color:var(--color-status-error,#ef4444)]">{error}</p>
        )}
      </div>
    </div>
  );
}
