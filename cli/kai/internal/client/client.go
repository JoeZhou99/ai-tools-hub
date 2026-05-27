// Package client is the typed SDK the CLI uses to talk to portal-api. The
// shapes deliberately mirror the JSON-tagged structs on the server side so a
// future move to OpenAPI-codegen is mechanical.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	base  *url.URL
	token string
	hc    *http.Client
}

func New(base, token string) (*Client, error) {
	u, err := url.Parse(strings.TrimSuffix(base, "/"))
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	return &Client{base: u, token: token, hc: &http.Client{Timeout: 30 * time.Second}}, nil
}

func (c *Client) WithToken(token string) *Client {
	cp := *c
	cp.token = token
	return &cp
}

// --- shapes ----------------------------------------------------------------

type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type SessionToken struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
	UserID      string    `json:"user_id"`
	Email       string    `json:"email"`
}

type Package struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Namespace   string    `json:"namespace"`
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name"`
	Description string    `json:"description"`
	Visibility  string    `json:"visibility"`
	OwnerTeam   string    `json:"owner_team"`
	Tags        []string  `json:"tags"`
	UpdatedAt   time.Time `json:"updated_at"`
	LatestVer   string    `json:"latest"`
}

type Version struct {
	ID          string          `json:"id"`
	PackageID   string          `json:"package_id"`
	Semver      string          `json:"semver"`
	Manifest    json.RawMessage `json:"manifest"`
	ArtifactURI string          `json:"artifact_uri"`
	ArtifactSHA string          `json:"artifact_sha"`
	Status      string          `json:"status"`
	PublishedAt *time.Time      `json:"published_at"`
	Signature   *string         `json:"signature,omitempty"`
	SbomURL     *string         `json:"sbom_url,omitempty"`
	ScanResult  json.RawMessage `json:"scan_result,omitempty"`
}

type PublishResponse struct {
	PackageID   string `json:"package_id"`
	VersionID   string `json:"version_id"`
	PresignURL  string `json:"presign_url,omitempty"`
	UploadKey   string `json:"upload_key,omitempty"`
	ArtifactURI string `json:"artifact_uri,omitempty"`

	// Status == "pending_approval" means the server hasn't created a version
	// row yet — a Feishu approval is in flight. The CLI prints Message
	// verbatim and exits without error so the user can retry once approved.
	Status  string `json:"status,omitempty"`
	Message string `json:"message,omitempty"`
}

type InstallToken struct {
	Token       string    `json:"token"`
	URL         string    `json:"url"`
	ExpiresAt   time.Time `json:"expires_at"`
	ArtifactURI string    `json:"artifact_uri"`
}

// --- auth ------------------------------------------------------------------

func (c *Client) DeviceCode(ctx context.Context) (*DeviceCode, error) {
	var out DeviceCode
	return &out, c.do(ctx, http.MethodPost, "/api/v1/auth/device/code", nil, &out)
}

type ExchangeReq struct {
	DeviceCode  string `json:"device_code"`
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
}

func (c *Client) ExchangeDeviceCode(ctx context.Context, req ExchangeReq) (*SessionToken, error) {
	var out SessionToken
	return &out, c.do(ctx, http.MethodPost, "/api/v1/auth/device/token", req, &out)
}

// Refresh swaps the current (still-valid) session JWT for a fresh one
// with a longer lifetime. portal-api uses the cached Feishu refresh_token
// to mint the new JWT, so the user doesn't have to interactively re-auth.
// Callers should treat a 401 as a hard "user must run kai login again"
// signal — the refresh path requires the *current* JWT to still pass
// requireAuth, by design (see api.go authRefresh comment).
func (c *Client) Refresh(ctx context.Context) (*SessionToken, error) {
	var out SessionToken
	return &out, c.do(ctx, http.MethodPost, "/api/v1/auth/refresh", nil, &out)
}

// InstallEventReport is the body shape for POST /api/v1/install-events.
// Semver may be empty if the CLI doesn't have a version pinned at the
// call site (rare but possible for sync flows when the catalog is racing
// against a yank).
type InstallEventReport struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Semver    string `json:"semver,omitempty"`
	IDE       string `json:"ide"`
	Scope     string `json:"scope"`  // "project" | "user"
	Source    string `json:"source"` // "install" | "sync"
}

// ReportInstallEvent fires a telemetry event for a successful CLI install
// or sync write. It deliberately returns no error: telemetry is best-
// effort and must not be on the critical path of `kai install`. A
// transient portal-api outage or a stale token shouldn't make the user
// think their install failed.
func (c *Client) ReportInstallEvent(ctx context.Context, r InstallEventReport) {
	_ = c.do(ctx, http.MethodPost, "/api/v1/install-events", r, nil)
}

// --- catalog ----------------------------------------------------------------

func (c *Client) ListPackages(ctx context.Context, kind, q string) ([]Package, error) {
	u := "/api/v1/packages"
	v := url.Values{}
	if kind != "" {
		v.Set("kind", kind)
	}
	if q != "" {
		v.Set("q", q)
	}
	if len(v) > 0 {
		u += "?" + v.Encode()
	}
	var out struct {
		Packages []Package `json:"packages"`
	}
	if err := c.do(ctx, http.MethodGet, u, nil, &out); err != nil {
		return nil, err
	}
	return out.Packages, nil
}

func (c *Client) GetPackage(ctx context.Context, kind, ns, name string) (*Package, error) {
	var p Package
	return &p, c.do(ctx, http.MethodGet,
		fmt.Sprintf("/api/v1/packages/%s/%s/%s", kind, ns, name), nil, &p)
}

func (c *Client) GetVersion(ctx context.Context, kind, ns, name, semver string) (*Version, error) {
	var v Version
	return &v, c.do(ctx, http.MethodGet,
		fmt.Sprintf("/api/v1/packages/%s/%s/%s/versions/%s", kind, ns, name, semver), nil, &v)
}

// --- publish ---------------------------------------------------------------

type PublishReq struct {
	DisplayName string          `json:"display_name"`
	Description string          `json:"description"`
	Visibility  string          `json:"visibility"`
	OwnerTeam   string          `json:"owner_team"`
	Tags        []string        `json:"tags"`
	Semver      string          `json:"semver"`
	Manifest    json.RawMessage `json:"manifest"`
	ArtifactURI string          `json:"artifact_uri,omitempty"`
	ArtifactSHA string          `json:"artifact_sha,omitempty"`
}

func (c *Client) Publish(ctx context.Context, kind, ns, name string, req PublishReq) (*PublishResponse, error) {
	var out PublishResponse
	return &out, c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/v1/packages/%s/%s/%s/versions", kind, ns, name), req, &out)
}

// --- install ---------------------------------------------------------------

type InstallTokenReq struct {
	Kind   string `json:"kind"`
	Ns     string `json:"namespace"`
	Name   string `json:"name"`
	Semver string `json:"semver,omitempty"`
}

func (c *Client) CreateInstallToken(ctx context.Context, req InstallTokenReq) (*InstallToken, error) {
	var out InstallToken
	return &out, c.do(ctx, http.MethodPost, "/api/v1/install-tokens", req, &out)
}

// --- subscriptions ---------------------------------------------------------

// Subscription is what GET /me/subscriptions returns per row.
type Subscription struct {
	Kind         string    `json:"kind"`
	Namespace    string    `json:"namespace"`
	Name         string    `json:"name"`
	IDE          string    `json:"ide"`
	LatestVer    string    `json:"latest_version"`
	SubscribedAt time.Time `json:"subscribed_at"`
}

func (c *Client) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	var out struct {
		Subscriptions []Subscription `json:"subscriptions"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/me/subscriptions", nil, &out); err != nil {
		return nil, err
	}
	return out.Subscriptions, nil
}

// Subscribe pins (kind/ns/name, ide). The server treats double-subscribes
// as a no-op so callers don't need to check first.
func (c *Client) Subscribe(ctx context.Context, kind, ns, name, ide string) error {
	q := url.Values{}
	q.Set("ide", ide)
	return c.do(ctx, http.MethodPut,
		fmt.Sprintf("/api/v1/me/subscriptions/%s/%s/%s?%s", kind, ns, name, q.Encode()), nil, nil)
}

func (c *Client) Unsubscribe(ctx context.Context, kind, ns, name, ide string) error {
	q := url.Values{}
	q.Set("ide", ide)
	return c.do(ctx, http.MethodDelete,
		fmt.Sprintf("/api/v1/me/subscriptions/%s/%s/%s?%s", kind, ns, name, q.Encode()), nil, nil)
}

// --- core do ---------------------------------------------------------------

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	u, err := c.base.Parse(path)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// APIError is the typed error CLI commands match on.
type APIError struct {
	Status int
	Body   string
}

// Error renders the API error for terminal display. portal-api wraps every
// 4xx/5xx in {"code":"...","message":"..."} — we surface just the message
// so the user sees the human-facing text instead of a wall of JSON. If
// the body doesn't parse (network/proxy error, mis-shaped response) we
// fall back to the raw body so we don't swallow signal.
func (e *APIError) Error() string {
	if msg := apiErrorMessage(e.Body); msg != "" {
		return msg
	}
	return fmt.Sprintf("api %d: %s", e.Status, e.Body)
}

func apiErrorMessage(body string) string {
	var env struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(body), &env) == nil && env.Message != "" {
		return env.Message
	}
	return ""
}

// IsNotFound reports whether err is a 404.
func IsNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}
