// Thin server-side API client for portal-api.
//
// We talk to the portal-api directly from React Server Components — no
// separate fetcher / data layer in M1. Keep this surface tiny; if it grows
// past ~10 endpoints we lift it into a typed SDK package.

const BASE_URL = process.env.PORTAL_API_URL ?? "http://localhost:8080";

export interface Package {
  id: string;
  kind: "mcp" | "skill";
  namespace: string;
  name: string;
  display_name: string;
  description: string;
  visibility: "private" | "internal" | "public";
  owner_team: string;
  tags: string[] | null;
  latest?: string;
  updated_at: string;
}

export interface Version {
  id: string;
  semver: string;
  status: "draft" | "pending" | "approved" | "published" | "yanked";
  manifest: Record<string, unknown>;
  artifact_uri: string;
  artifact_sha: string;
  published_at?: string;
  created_at: string;
  signature?: string;
  sbom_url?: string;
  scan_result?: Record<string, unknown>;
  // Publisher fields (populated by ListVersions). When the user logged
  // in with Feishu we get an open_id, which the detail page turns into
  // an applink that opens a chat with them.
  published_by_email?: string;
  published_by_name?: string;
  published_by_feishu_open_id?: string;
}

export interface PackageDetail extends Package {
  versions?: Version[];
  // Number of `install_events` rows in the last 30 days. portal-api's
  // getPackage handler fills this; list endpoints omit it.
  install_count_30d?: number;
}

interface ListResp {
  packages: Package[];
}

async function get<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE_URL}${path}`, {
    cache: "no-store",
    ...init,
    headers: { Accept: "application/json", ...(init?.headers ?? {}) },
  });
  if (!res.ok) {
    throw new Error(`portal-api ${path} → ${res.status} ${res.statusText}`);
  }
  return (await res.json()) as T;
}

export async function listPackages(opts?: {
  kind?: "mcp" | "skill";
  q?: string;
}): Promise<Package[]> {
  const params = new URLSearchParams();
  if (opts?.kind) params.set("kind", opts.kind);
  if (opts?.q) params.set("q", opts.q);
  const qs = params.toString();
  const data = await get<ListResp>(`/api/v1/packages${qs ? `?${qs}` : ""}`);
  return data.packages ?? [];
}

export async function getPackage(
  kind: "mcp" | "skill",
  ns: string,
  name: string,
): Promise<PackageDetail> {
  return get<PackageDetail>(`/api/v1/packages/${kind}/${ns}/${name}`);
}

export async function listVersions(
  kind: "mcp" | "skill",
  ns: string,
  name: string,
): Promise<Version[]> {
  const data = await get<{ versions: Version[] }>(
    `/api/v1/packages/${kind}/${ns}/${name}/versions`,
  );
  return data.versions ?? [];
}

// ---------------------------------------------------------------------------
// Approvals (server-side, unauthenticated)
// ---------------------------------------------------------------------------

export interface ApprovalWithContext {
  id: string;
  version_id: string | null;
  state: "pending" | "approved" | "rejected";
  reviewer_id?: string;
  comment: string;
  decided_at?: string;
  created_at: string;
  // Resolved from versions/packages — populated only after the approval
  // has been consumed (used_at set) or for legacy webhook-era rows.
  package_kind: string;
  package_namespace: string;
  package_name: string;
  package_display_name: string;
  version_semver: string;
  published_by_email: string;
  // Pull-flow form snapshot (migration 0007). Populated at approval-create
  // time, so it's authoritative for pending / rejected rows that don't
  // have a version yet. Callers should prefer the form_* fields when
  // version_id is null.
  requester_id?: string;
  form_kind?: string;
  form_namespace?: string;
  form_name?: string;
  form_version?: string;
  used_at?: string;
  used_for_version_id?: string;
  expires_at?: string;
}

// approvalRef returns "<kind>/<ns>/<name>" no matter which side of the
// pull-flow split an approval is on.
export function approvalRef(a: ApprovalWithContext): {
  kind: string;
  namespace: string;
  name: string;
  semver: string;
} {
  const kind = a.package_kind || a.form_kind || "";
  const namespace = a.package_namespace || a.form_namespace || "";
  const name = a.package_name || a.form_name || "";
  const semver = a.version_semver || a.form_version || "";
  return { kind, namespace, name, semver };
}

export async function listApprovals(state?: string): Promise<ApprovalWithContext[]> {
  const params = new URLSearchParams();
  if (state) params.set("state", state);
  const qs = params.toString();
  const data = await get<{ approvals: ApprovalWithContext[] }>(
    `/api/v1/approvals${qs ? `?${qs}` : ""}`,
  );
  return data.approvals ?? [];
}

// ---------------------------------------------------------------------------
// Client-side authenticated helpers (via Next.js rewrite proxy)
// ---------------------------------------------------------------------------

const PROXY_BASE = "/api/portal";

async function authedFetch<T>(
  method: string,
  path: string,
  token: string,
  body?: unknown,
): Promise<T> {
  const res = await fetch(`${PROXY_BASE}${path}`, {
    method,
    cache: "no-store",
    headers: {
      Accept: "application/json",
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
      Authorization: `Bearer ${token}`,
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) {
    const text = await res.text().catch(() => "");
    throw new Error(`portal-api ${method} ${path} → ${res.status} ${text}`.trim());
  }
  const ct = res.headers.get("content-type") ?? "";
  if (ct.includes("application/json")) return (await res.json()) as T;
  return undefined as unknown as T;
}

export function authedGet<T>(path: string, token: string) {
  return authedFetch<T>("GET", path, token);
}
export function authedPost<T>(path: string, token: string, body: unknown) {
  return authedFetch<T>("POST", path, token, body);
}
export function authedPut<T>(path: string, token: string, body?: unknown) {
  return authedFetch<T>("PUT", path, token, body);
}
export function authedDelete<T>(path: string, token: string) {
  return authedFetch<T>("DELETE", path, token);
}

// ---------------------------------------------------------------------------
// Authenticated user (settings page, etc.)
// ---------------------------------------------------------------------------

// Me mirrors what GET /api/v1/auth/me returns. has_refresh tells the
// settings page whether a Feishu refresh token is cached so the session
// can extend itself silently — useful for the "session" status row.
export interface Me {
  user_id: string;
  email: string;
  display_name?: string;
  avatar_url?: string;
  feishu_open_id?: string;
  has_refresh?: boolean;
  is_admin?: boolean;
}

export async function getMe(token: string): Promise<Me> {
  // Server-side call: bypass the portal-web rewrite (which only works in
  // the browser, since relative URLs have no base on Node) and hit
  // portal-api directly with the same BASE_URL the public read calls use.
  const res = await fetch(`${BASE_URL}/api/v1/auth/me`, {
    cache: "no-store",
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) throw new Error(`auth/me ${res.status}`);
  return (await res.json()) as Me;
}

// ---------------------------------------------------------------------------
// Teams (public read)
// ---------------------------------------------------------------------------

export interface Team {
  id: string;
  slug: string;
  display_name: string;
}

// Cached map id → display_name for the package detail page. We only refresh
// when the page renders (not memoised between requests on purpose — the
// team table is tiny and rarely changes; staleness isn't an issue).
export async function listTeams(): Promise<Team[]> {
  const res = await fetch(`${BASE_URL}/api/v1/teams`, { cache: "no-store" });
  if (!res.ok) return [];
  const data = (await res.json()) as { teams?: Team[] };
  return data.teams ?? [];
}

// ---------------------------------------------------------------------------
// Subscriptions (client-side, authenticated)
// ---------------------------------------------------------------------------

export interface Subscription {
  kind: string;
  namespace: string;
  name: string;
  ide: string;
  latest_version: string;
  subscribed_at: string;
}

export async function listMySubscriptions(token: string): Promise<Subscription[]> {
  const data = await authedGet<{ subscriptions: Subscription[] }>("/me/subscriptions", token);
  return data.subscriptions ?? [];
}

// ---------------------------------------------------------------------------
// Publish (client-side, authenticated)
// ---------------------------------------------------------------------------

export interface PublishRequest {
  display_name: string;
  description: string;
  visibility: string;
  owner_team: string;
  tags: string[];
  semver: string;
  manifest: unknown;
  artifact_uri?: string;
  artifact_sha?: string;
}

export interface PublishResponse {
  package_id: string;
  version_id: string;
  presign_url?: string;
  upload_key?: string;
  artifact_uri?: string;
  status?: string;
}

export async function publishVersion(
  kind: string,
  ns: string,
  name: string,
  body: PublishRequest,
  token: string,
): Promise<PublishResponse> {
  return authedPost<PublishResponse>(`/packages/${kind}/${ns}/${name}/versions`, token, body);
}
