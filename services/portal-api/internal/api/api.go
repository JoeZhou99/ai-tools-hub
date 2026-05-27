// Package api wires HTTP handlers for portal-api. Echo handles routing,
// middleware, and request/response (de)serialization. We keep everything
// here in plain functions returning typed errors; the central error
// renderer turns those into the platform's stable error envelope.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	commonauth "github.com/org/ai-tools-hub/packages/go-common/auth"
	commonerrors "github.com/org/ai-tools-hub/packages/go-common/errors"

	"github.com/org/ai-tools-hub/packages/go-common/objstore"

	"github.com/org/ai-tools-hub/services/portal-api/internal/auth"
	"github.com/org/ai-tools-hub/services/portal-api/internal/feishu"
	"github.com/org/ai-tools-hub/services/portal-api/internal/store"
)

// semverRE matches SemVer 2.0.0 with two project-specific tightenings:
// build metadata ("+sha.abcd") is rejected because '+' is not URL-safe and
// versions appear in /packages/.../versions/:semver, and pre-release numeric
// identifiers may not have leading zeros (per the spec). CalVer that follows
// YYYY.M.D — npm's @modelcontextprotocol/* packages do this — is a valid
// semver and passes.
var semverRE = regexp.MustCompile(
	`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)` +
		`(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?$`,
)

type Server struct {
	store           *store.Store
	auth            *auth.Service
	obj             *objstore.Client
	feishu          *feishu.Client    // nil when FEISHU_APP_ID is unset
	feishuFieldMap  *feishu.FieldMap  // nil unless approvalEnabled; resolved at startup
	approvalEnabled bool              // gates the publish-with-approval path independently of OAuth
	portalWebURL    string            // origin to bounce back to after Feishu OAuth completes
	echo            *echo.Echo
}

type Config struct {
	Store           *store.Store
	Auth            *auth.Service
	Obj             *objstore.Client
	Feishu          *feishu.Client   // may be nil
	FeishuFieldMap  *feishu.FieldMap // required when ApprovalEnabled is true
	ApprovalEnabled bool             // requires Feishu approval scopes; independent of OAuth
	PortalWebURL    string           // e.g. http://localhost:3000; required for the Feishu OAuth bounce
}

func NewServer(cfg Config) *Server {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Use(middleware.Recover())
	e.Use(middleware.RequestID())
	e.Use(middleware.Gzip())
	e.HTTPErrorHandler = renderError

	s := &Server{
		store:           cfg.Store,
		auth:            cfg.Auth,
		obj:             cfg.Obj,
		feishu:          cfg.Feishu,
		feishuFieldMap:  cfg.FeishuFieldMap,
		approvalEnabled: cfg.ApprovalEnabled,
		portalWebURL:    strings.TrimRight(cfg.PortalWebURL, "/"),
		echo:            e,
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.echo }

func (s *Server) routes() {
	e := s.echo
	e.GET("/healthz", s.healthz)

	v1 := e.Group("/api/v1")

	// Auth — unauthenticated.
	v1.POST("/auth/device/code", s.deviceCode)
	v1.POST("/auth/device/token", s.deviceExchange)
	v1.GET("/auth/feishu/login", s.feishuLogin)
	v1.GET("/auth/feishu/callback", s.feishuCallback)
	v1.GET("/auth/config", s.authConfig)

	// Read-only catalog — unauthenticated for "internal" packages, M1 doesn't
	// enforce visibility scoping; M2 hardens this.
	v1.GET("/packages", s.listPackages)
	v1.GET("/packages/:kind/:ns/:name", s.getPackage)
	v1.GET("/packages/:kind/:ns/:name/versions", s.listVersions)
	v1.GET("/packages/:kind/:ns/:name/versions/:semver", s.getVersion)

	// Approvals — read-only list for the web inbox.
	v1.GET("/approvals", s.listApprovals)

	// Write operations require a session token.
	authed := v1.Group("", s.requireAuth)
	authed.GET("/auth/me", s.authMe)
	authed.POST("/auth/refresh", s.authRefresh)
	authed.POST("/auth/device/bind", s.authDeviceBind)
	authed.POST("/auth/logout", s.authLogout)
	authed.POST("/packages/:kind/:ns/:name/versions", s.publishVersion)
	authed.POST("/packages/:kind/:ns/:name/versions/:semver/yank", s.yankVersion)
	authed.DELETE("/packages/:kind/:ns/:name/versions/:semver/yank", s.unYankVersion)
	authed.POST("/install-tokens", s.createInstallToken)
	authed.POST("/install-events", s.reportInstallEvent)

	// Subscriptions — per-user pinned set of (package, ide) tuples that the
	// CLI's `kai sync` reconciles against the local IDE config.
	authed.GET("/me/subscriptions", s.listMySubscriptions)
	authed.PUT("/me/subscriptions/:kind/:ns/:name", s.subscribePackage)
	authed.DELETE("/me/subscriptions/:kind/:ns/:name", s.unsubscribePackage)

	// Teams.
	v1.GET("/teams", s.listTeams)                               // unauthenticated read
	authed.POST("/teams", s.createTeam)
	v1.GET("/teams/:slug", s.getTeam)                           // unauthenticated read
	v1.GET("/teams/:slug/members", s.listTeamMembers)           // unauthenticated read
	authed.PUT("/teams/:slug/members/:user_id", s.addTeamMember)
	authed.DELETE("/teams/:slug/members/:user_id", s.removeTeamMember)
	authed.GET("/me/teams", s.listMyTeams)

	// Token consumption (artifact download) is unauthenticated — the token
	// itself is the bearer credential. CLI follows the redirect to MinIO.
	v1.GET("/install/:token", s.consumeInstallToken)

	// Feishu webhook — unauthenticated; validated by the app verification
	// token inside the payload. Handles URL verification handshake and
	// approval_instance status-change events.
	v1.POST("/webhooks/feishu", s.feishuWebhook)
}

// --- handlers ---------------------------------------------------------------

func (s *Server) healthz(c echo.Context) error {
	if err := s.store.Ping(c.Request().Context()); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeUnavailable, "db unhealthy")
	}
	return c.JSON(http.StatusOK, echo.Map{"status": "ok"})
}

func (s *Server) deviceCode(c echo.Context) error {
	dc, err := s.auth.IssueDeviceCode(c.Request().Context())
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "issue device code")
	}
	return c.JSON(http.StatusOK, dc)
}

func (s *Server) deviceExchange(c echo.Context) error {
	var req auth.ExchangeRequest
	if err := c.Bind(&req); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
	}
	tok, err := s.auth.ExchangeDeviceCode(c.Request().Context(), req)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeUnauthorized, "exchange failed: "+err.Error())
	}
	return c.JSON(http.StatusOK, tok)
}

// --- Feishu OAuth ----------------------------------------------------------

// feishuStateCookie holds the CSRF token we plant before the redirect.
// SameSite=Lax is necessary because the response from Feishu is a top-level
// GET; Strict would drop the cookie. Path=/ so the same value is sent back
// on the callback regardless of which proxy path the browser uses.
const feishuStateCookie = "feishu_oauth_state"
const feishuStateTTL = 10 * time.Minute

// feishuLogin initiates the OAuth authorization-code flow.
//
//	GET /api/v1/auth/feishu/login?next=/somewhere
//
// We generate a random state, stash it in a cookie, and 302 the browser to
// the Feishu consent screen. `next` (optional) is round-tripped through the
// state value so the post-login redirect lands on whatever the user was
// trying to reach. We pack it into state directly (encoded), which is fine
// for an opaque blob — no need for a separate cookie.
func (s *Server) feishuLogin(c echo.Context) error {
	if !s.auth.FeishuEnabled() {
		return commonerrors.New(commonerrors.CodeNotFound, "feishu oauth not configured")
	}
	next := c.QueryParam("next")
	if next == "" || !strings.HasPrefix(next, "/") {
		next = "/"
	}
	nonce := randomBase64(24)
	// State payload: "<nonce>:<next>" — base64-encoded so it survives URL
	// transport without needing two cookies.
	statePayload := nonce + ":" + next
	state := base64.RawURLEncoding.EncodeToString([]byte(statePayload))

	c.SetCookie(&http.Cookie{
		Name:     feishuStateCookie,
		Value:    nonce,
		Path:     "/",
		Expires:  time.Now().Add(feishuStateTTL),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	return c.Redirect(http.StatusFound, s.auth.FeishuAuthorizeURL(state))
}

// feishuCallback completes the flow: validates state, exchanges the code
// for a session JWT, and 302s the browser back to portal-web carrying the
// token in query params. The portal-web complete page reads them and
// transfers the values into cookies on portal-web's origin (matching the
// dev-mode login pattern).
func (s *Server) feishuCallback(c echo.Context) error {
	if !s.auth.FeishuEnabled() {
		return commonerrors.New(commonerrors.CodeNotFound, "feishu oauth not configured")
	}
	if s.portalWebURL == "" {
		return commonerrors.New(commonerrors.CodeInternal, "PORTAL_WEB_URL not configured")
	}

	if errParam := c.QueryParam("error"); errParam != "" {
		return s.feishuRedirectError(c, "feishu_error:"+errParam)
	}

	code := c.QueryParam("code")
	state := c.QueryParam("state")
	if code == "" || state == "" {
		return s.feishuRedirectError(c, "missing_code_or_state")
	}

	stateBytes, err := base64.RawURLEncoding.DecodeString(state)
	if err != nil {
		return s.feishuRedirectError(c, "bad_state")
	}
	parts := strings.SplitN(string(stateBytes), ":", 2)
	if len(parts) != 2 {
		return s.feishuRedirectError(c, "bad_state")
	}
	nonceFromState, next := parts[0], parts[1]
	if !strings.HasPrefix(next, "/") {
		next = "/"
	}

	cookie, err := c.Cookie(feishuStateCookie)
	if err != nil || cookie.Value == "" {
		return s.feishuRedirectError(c, "missing_state_cookie")
	}
	// Constant-time compare protects against timing leaks. The values are
	// short so the practical risk is low, but it's a one-liner.
	if subtleEq(cookie.Value, nonceFromState) {
		// fall through
	} else {
		return s.feishuRedirectError(c, "state_mismatch")
	}

	// One-shot cookie: clear it after use.
	c.SetCookie(&http.Cookie{
		Name: feishuStateCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
	})

	tok, user, err := s.auth.FeishuLogin(c.Request().Context(), code)
	if err != nil {
		return s.feishuRedirectError(c, "exchange_failed:"+err.Error())
	}
	_ = s.store.AuditAppend(c.Request().Context(), user.ID, "user.feishu_login", user.Email, nil)

	q := url.Values{}
	q.Set("token", tok.AccessToken)
	q.Set("user_id", tok.UserID)
	q.Set("email", tok.Email)
	q.Set("name", user.DisplayName)
	q.Set("avatar_url", user.AvatarURL)
	if user.IsAdmin {
		q.Set("is_admin", "1")
	}
	q.Set("next", next)
	return c.Redirect(http.StatusFound, s.portalWebURL+"/auth/feishu/complete?"+q.Encode())
}

func (s *Server) feishuRedirectError(c echo.Context, reason string) error {
	if s.portalWebURL == "" {
		return commonerrors.New(commonerrors.CodeUnauthorized, "feishu login: "+reason)
	}
	q := url.Values{}
	q.Set("error", reason)
	return c.Redirect(http.StatusFound, s.portalWebURL+"/auth/feishu/complete?"+q.Encode())
}

// randomBase64 returns n random bytes URL-safe-base64-encoded.
func randomBase64(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// subtleEq is a length-independent constant-time string compare.
func subtleEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

// --- session endpoints -----------------------------------------------------

// authConfig advertises the configured login mechanisms so the frontend can
// hide UI it can't use (the dev-mode email form is hidden whenever Feishu
// is wired). Purely informational — the actual gate is server-side.
func (s *Server) authConfig(c echo.Context) error {
	return c.JSON(http.StatusOK, echo.Map{
		"feishu_enabled": s.auth.FeishuEnabled(),
		"dev_mode":       !s.auth.FeishuEnabled(),
	})
}

// authMe returns the canonical view of the current user. The frontend calls
// this on every page load to populate the avatar / display name / admin
// badge without having to decode the JWT itself.
func (s *Server) authMe(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	u, err := s.store.GetUserByID(c.Request().Context(), subject.UserID)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeUnauthorized, "user not found")
	}
	return c.JSON(http.StatusOK, echo.Map{
		"user_id":         u.ID,
		"email":           u.Email,
		"display_name":    u.DisplayName,
		"avatar_url":      u.AvatarURL,
		"is_admin":        u.IsAdmin,
		"has_refresh":     len(u.RefreshTokenEncrypted) > 0,
		"feishu_open_id":  u.FeishuOpenID,
	})
}

// authRefresh issues a new session JWT, rotating the Feishu refresh_token
// in the process. Caller must present the current (possibly close-to-
// expiring) JWT so we can identify them; if the JWT is already expired,
// the requireAuth middleware will 401 first and the frontend will redirect
// to login. That's intentional — a long-dead session shouldn't silently
// resurrect.
func (s *Server) authRefresh(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	if !s.auth.FeishuEnabled() {
		return commonerrors.New(commonerrors.CodeNotFound, "refresh requires feishu login mode")
	}
	tok, _, err := s.auth.FeishuRefresh(c.Request().Context(), subject.UserID)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeUnauthorized, "refresh failed: "+err.Error())
	}
	return c.JSON(http.StatusOK, tok)
}

// authLogout: clears the user's stored refresh_token so the silent-refresh
// path cannot revive the session even if the JWT cookie sticks around
// somewhere. The browser cookie is cleared client-side; this is the
// server-side counterpart.
func (s *Server) authLogout(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	// Pass nil ciphertext and zero expiry to wipe the row.
	if err := s.store.UpdateUserSession(c.Request().Context(),
		subject.UserID, "", "", nil, time.Time{}); err != nil {
		// Best-effort: a failed wipe shouldn't block the user from signing out.
		_ = err
	}
	_ = s.store.AuditAppend(c.Request().Context(), subject.UserID, "user.logout", subject.Email, nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "ok"})
}

// authDeviceBind ties a CLI-issued device_code to the currently
// authenticated browser session. The browser side (portal-web /cli/authorize
// page) calls this after the user has confirmed the user_code matches what
// kai displayed in their terminal.
type deviceBindRequest struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
}

func (s *Server) authDeviceBind(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	var req deviceBindRequest
	if err := c.Bind(&req); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
	}
	if req.DeviceCode == "" || req.UserCode == "" {
		return commonerrors.New(commonerrors.CodeBadRequest, "device_code and user_code required")
	}
	if err := s.auth.BindDeviceCode(c.Request().Context(), req.DeviceCode, req.UserCode, subject.UserID); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "bind failed: "+err.Error())
	}
	_ = s.store.AuditAppend(c.Request().Context(), subject.UserID, "auth.cli_bind", req.UserCode, nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "ok"})
}

func (s *Server) listPackages(c echo.Context) error {
	kind := c.QueryParam("kind") // "" => any
	q := c.QueryParam("q")
	pkgs, err := s.store.ListPackages(c.Request().Context(), kind, q, 50)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"packages": pkgs})
}

func (s *Server) getPackage(c echo.Context) error {
	ctx := c.Request().Context()
	p, err := s.store.GetPackage(ctx, c.Param("kind"), c.Param("ns"), c.Param("name"))
	if err != nil {
		return wrapNotFound(err, "package")
	}
	// Telemetry pill on the detail page. A DB hiccup here shouldn't tank
	// the whole detail response — degrade to 0 and let the client decide
	// whether to hide the field.
	count, _ := s.store.CountInstallsInWindow(ctx, p.ID, 30*24*time.Hour)
	return c.JSON(http.StatusOK, echo.Map{
		"id":               p.ID,
		"kind":             p.Kind,
		"namespace":        p.Namespace,
		"name":             p.Name,
		"display_name":     p.DisplayName,
		"description":      p.Description,
		"visibility":       p.Visibility,
		"owner_team":       p.OwnerTeam,
		"tags":             p.Tags,
		"updated_at":       p.UpdatedAt,
		"latest":           p.LatestVer,
		"install_count_30d": count,
	})
}

func (s *Server) listVersions(c echo.Context) error {
	p, err := s.store.GetPackage(c.Request().Context(),
		c.Param("kind"), c.Param("ns"), c.Param("name"))
	if err != nil {
		return wrapNotFound(err, "package")
	}
	versions, err := s.store.ListVersions(c.Request().Context(), p.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"versions": versions})
}

func (s *Server) getVersion(c echo.Context) error {
	p, err := s.store.GetPackage(c.Request().Context(),
		c.Param("kind"), c.Param("ns"), c.Param("name"))
	if err != nil {
		return wrapNotFound(err, "package")
	}
	v, err := s.store.GetVersion(c.Request().Context(), p.ID, c.Param("semver"))
	if err != nil {
		return wrapNotFound(err, "version")
	}
	return c.JSON(http.StatusOK, v)
}

// --- approvals -------------------------------------------------------------

func (s *Server) listApprovals(c echo.Context) error {
	state := c.QueryParam("state") // "" => all
	approvals, err := s.store.ListApprovals(c.Request().Context(), state)
	if err != nil {
		return err
	}
	if approvals == nil {
		approvals = []*store.ApprovalWithContext{}
	}
	return c.JSON(http.StatusOK, echo.Map{"approvals": approvals})
}

// --- publish ---------------------------------------------------------------

type publishRequest struct {
	DisplayName string          `json:"display_name"`
	Description string          `json:"description"`
	Visibility  string          `json:"visibility"`
	OwnerTeam   string          `json:"owner_team"`
	Tags        []string        `json:"tags"`
	Semver      string          `json:"semver"`
	Manifest    json.RawMessage `json:"manifest"`
	ArtifactURI string          `json:"artifact_uri"`
	ArtifactSHA string          `json:"artifact_sha"`
}

type publishResponse struct {
	PackageID string `json:"package_id"`
	VersionID string `json:"version_id"`

	// PresignURL is set only when the publish request omits artifact_uri:
	// portal-api presigns an S3 PUT and the publisher uploads, then re-calls
	// publish with the same body but artifact_uri filled in.
	PresignURL string `json:"presign_url,omitempty"`
	UploadKey  string `json:"upload_key,omitempty"`
	// ArtifactURI is the canonical s3:// URI the publisher should send back
	// in the second publish call. Returned alongside PresignURL so the client
	// doesn't have to know the bucket name.
	ArtifactURI string `json:"artifact_uri,omitempty"`

	// Status is "pending_approval" when the Feishu approval flow is active
	// and the publish hasn't yet cleared review. Absent (omitted) when the
	// version was auto-published or successfully consumed an approval.
	Status string `json:"status,omitempty"`
	// Message is human-readable text the CLI surfaces verbatim to the user
	// (e.g. "审批已发起，请等待上级批准"). Only set alongside Status.
	Message string `json:"message,omitempty"`
}

func (s *Server) publishVersion(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	kind, ns, name := c.Param("kind"), c.Param("ns"), c.Param("name")
	if kind != "mcp" && kind != "skill" {
		return commonerrors.New(commonerrors.CodeBadRequest, "kind must be 'mcp' or 'skill'")
	}

	var req publishRequest
	if err := c.Bind(&req); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
	}
	if req.Semver == "" {
		return commonerrors.New(commonerrors.CodeBadRequest, "semver required")
	}
	if !semverRE.MatchString(req.Semver) {
		return commonerrors.New(commonerrors.CodeBadRequest,
			"semver must be SemVer 2.0.0 (MAJOR.MINOR.PATCH, no leading zeros, no '+build' metadata, no 'v' prefix); got "+req.Semver)
	}
	if req.Visibility == "" {
		req.Visibility = "internal"
	}

	// Resolve owner_team:
	//  - first publish of a new package → use the user's primary team
	//    (the first one ListTeamsForUser returns)
	//  - subsequent publish → reuse the existing owner_team and check the
	//    publisher is a member of it; reject otherwise so a random user
	//    can't bump someone else's package
	ctx := c.Request().Context()
	existing, err := s.store.GetPackage(ctx, kind, ns, name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "load existing package")
	}
	userTeams, err := s.store.ListTeamsForUser(ctx, subject.UserID)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "list user teams")
	}
	if existing != nil {
		// Override any user-supplied owner_team — packages don't change
		// ownership through a regular publish call.
		req.OwnerTeam = existing.OwnerTeam
		if !userInTeam(userTeams, existing.OwnerTeam) {
			return commonerrors.New(commonerrors.CodeForbidden,
				"you are not a member of "+existing.OwnerTeam+", which owns "+kind+"/"+ns+"/"+name)
		}
	} else {
		if req.OwnerTeam == "" {
			if len(userTeams) == 0 {
				return commonerrors.New(commonerrors.CodeBadRequest,
					"you are not a member of any team — ask an admin to add you before publishing")
			}
			req.OwnerTeam = userTeams[0].ID
		} else if !userInTeam(userTeams, req.OwnerTeam) {
			return commonerrors.New(commonerrors.CodeForbidden,
				"you are not a member of "+req.OwnerTeam)
		}
	}

	pkgID, err := s.store.UpsertPackage(ctx, &store.Package{
		Kind: kind, Namespace: ns, Name: name,
		DisplayName: req.DisplayName, Description: req.Description,
		Visibility: req.Visibility, OwnerTeam: req.OwnerTeam, Tags: req.Tags,
	})
	if err != nil {
		return err
	}

	// Two-phase upload: first call gets a presigned URL.
	if req.ArtifactURI == "" {
		key := kind + "/" + ns + "/" + name + "/" + req.Semver + "/" + uuid.NewString() + ".tgz"
		uploadURL, canonicalURI, err := s.obj.PresignPut(ctx, key, 15*time.Minute)
		if err != nil {
			return commonerrors.Wrap(err, commonerrors.CodeInternal, "presign put")
		}
		return c.JSON(http.StatusAccepted, publishResponse{
			PackageID: pkgID, PresignURL: uploadURL, UploadKey: key, ArtifactURI: canonicalURI,
		})
	}

	target := kind + "/" + ns + "/" + name + "@" + req.Semver
	v := &store.Version{
		PackageID: pkgID, Semver: req.Semver, Manifest: req.Manifest,
		ArtifactURI: req.ArtifactURI, ArtifactSHA: req.ArtifactSHA,
	}

	// Pull-only Feishu approval flow (migration 0007).
	//
	// At most one active approval per user; we never trust webhooks, so we
	// poll Feishu's GetInstance on every publish retry. The version row is
	// created only after we observe APPROVED + form-match — pre-approval
	// retries don't pollute the versions table.
	if s.approvalEnabled && s.feishu.Enabled() {
		return s.publishWithApproval(c, ctx, subject, kind, ns, name, target, pkgID, &req, v)
	}

	// Auto-publish: no approval required (M1 behaviour preserved).
	if err := s.store.CreateVersion(ctx, v, subject.UserID); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeConflict, "version exists or invalid")
	}
	_ = s.store.AuditAppend(ctx, subject.UserID, "version.publish", target, nil)
	return c.JSON(http.StatusCreated, publishResponse{PackageID: pkgID, VersionID: v.ID})
}

// publishWithApproval implements the pull-only Feishu approval state machine.
// See ADR / plan notes; the three outcomes are:
//
//  1. no active approval → create one in Feishu, return 202 pending_approval
//  2. active pending → poll Feishu; PENDING returns 202, APPROVED falls
//     through to the consume path, REJECTED/CANCELED/DELETED rolls into (1)
//  3. active approved-but-unused → strict-match form fields against this
//     publish request; on match, create the version and stamp the approval
//     as used (atomic), on mismatch return 409
func (s *Server) publishWithApproval(
	c echo.Context, ctx context.Context, subject *commonauth.Subject,
	kind, ns, name, target, pkgID string, req *publishRequest, v *store.Version,
) error {
	active, err := s.store.GetActiveApprovalByRequester(ctx, subject.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "load active approval")
	}

	// (1) no active approval — create one.
	if errors.Is(err, store.ErrNotFound) {
		return s.createApprovalAndRespond(c, ctx, subject, kind, ns, name, req,
			"已为你创建飞书审批，请等待上级批准后重新执行 kai publish")
	}

	// (2) active pending — poll Feishu for the latest verdict.
	if active.State == "pending" {
		if active.FeishuInstanceCode == nil {
			return commonerrors.New(commonerrors.CodeInternal,
				"approval row "+active.ID+" missing feishu_instance_code")
		}
		inst, err := s.feishu.GetInstance(ctx, *active.FeishuInstanceCode)
		if err != nil {
			return commonerrors.Wrap(err, commonerrors.CodeUnavailable, "query feishu instance")
		}
		switch inst.Status {
		case "PENDING":
			return c.JSON(http.StatusAccepted, publishResponse{
				PackageID: pkgID, Status: "pending_approval",
				Message: "审批仍在等待中，请催一下上级",
			})
		case "APPROVED":
			if err := s.store.MarkApprovalApproved(ctx, *active.FeishuInstanceCode); err != nil {
				return commonerrors.Wrap(err, commonerrors.CodeInternal, "mark approval approved")
			}
			active.State = "approved"
			// fall through to the (3) consume path below
		case "REJECTED", "CANCELED", "DELETED":
			if err := s.store.MarkApprovalRejected(ctx, *active.FeishuInstanceCode); err != nil {
				return commonerrors.Wrap(err, commonerrors.CodeInternal, "mark approval rejected")
			}
			return s.createApprovalAndRespond(c, ctx, subject, kind, ns, name, req,
				"上一条审批已被拒绝/撤销，已为你创建新的审批，请等待上级批准后重新执行 kai publish")
		default:
			return commonerrors.New(commonerrors.CodeUnavailable,
				"unexpected feishu instance status: "+inst.Status)
		}
	}

	// (3) active approved-but-unused — must match this publish exactly.
	if !approvalMatchesPublish(active, kind, ns, name, req.Semver) {
		fk, fn2, fns, fv := derefStr(active.FormKind), derefStr(active.FormName),
			derefStr(active.FormNamespace), derefStr(active.FormVersion)
		return commonerrors.New(commonerrors.CodeConflict,
			"你已有一条针对 "+fk+"/"+fns+"/"+fn2+"@"+fv+
				" 的审批，不能用来发布 "+kind+"/"+ns+"/"+name+"@"+req.Semver+
				"；请在飞书撤销那条审批后重试，或调整 publish 参数")
	}

	if err := s.store.CreateVersion(ctx, v, subject.UserID); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeConflict, "version exists or invalid")
	}
	if err := s.store.ConsumeApproval(ctx, active.ID, v.ID); err != nil {
		// Race lost — another publish on this user already consumed it.
		// The version we just inserted is stranded; surface as conflict so
		// the user retries (next attempt creates a fresh approval).
		return commonerrors.Wrap(err, commonerrors.CodeConflict, "approval already consumed; retry publish")
	}
	_ = s.store.AuditAppend(ctx, subject.UserID, "version.publish", target, nil)
	return c.JSON(http.StatusCreated, publishResponse{PackageID: pkgID, VersionID: v.ID})
}

// createApprovalAndRespond submits a fresh Feishu approval instance and
// records the corresponding pull-flow row. Returns 202 pending_approval.
// Used by both the "no active approval" and the "prior approval rejected"
// branches of publishWithApproval.
func (s *Server) createApprovalAndRespond(
	c echo.Context, ctx context.Context, subject *commonauth.Subject,
	kind, ns, name string, req *publishRequest, message string,
) error {
	openID, err := s.resolvePublisherOpenID(ctx, subject)
	if err != nil {
		return err
	}
	approvalCode, err := s.store.GetPlatformSetting(ctx, "feishu_approval_code")
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "feishu approval not initialized")
	}
	formJSON, err := buildApprovalForm(s.feishuFieldMap, kind, ns, name, req.Semver, subject.Email, req.Description)
	if err != nil {
		return err
	}
	instanceCode, err := s.feishu.CreateInstance(ctx, feishu.CreateInstanceRequest{
		ApprovalCode: approvalCode,
		FormJSON:     formJSON,
		OpenID:       openID,
	})
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeUnavailable, "create feishu approval")
	}
	const approvalTTL = 7 * 24 * time.Hour
	if _, err := s.store.CreatePublishApproval(ctx, subject.UserID, instanceCode,
		kind, ns, name, req.Semver, time.Now().Add(approvalTTL)); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "record approval")
	}
	target := kind + "/" + ns + "/" + name + "@" + req.Semver
	_ = s.store.AuditAppend(ctx, subject.UserID, "version.submit", target, nil)
	return c.JSON(http.StatusAccepted, publishResponse{
		Status: "pending_approval", Message: message,
	})
}

// resolvePublisherOpenID prefers the open_id stored at OAuth-login time and
// falls back to a contact-API lookup for users predating the open_id column.
func (s *Server) resolvePublisherOpenID(ctx context.Context, subject *commonauth.Subject) (string, error) {
	publisher, err := s.store.GetUserByID(ctx, subject.UserID)
	if err != nil {
		return "", commonerrors.Wrap(err, commonerrors.CodeInternal, "load publisher")
	}
	if publisher.FeishuOpenID != "" {
		return publisher.FeishuOpenID, nil
	}
	openID, err := s.feishu.LookupUserByEmail(ctx, subject.Email)
	if err != nil {
		return "", commonerrors.Wrap(err, commonerrors.CodeBadRequest,
			"cannot find Feishu user for "+subject.Email+" (sign in with Feishu to populate open_id)")
	}
	return openID, nil
}

func userInTeam(teams []*store.Team, teamID string) bool {
	for _, t := range teams {
		if t.ID == teamID {
			return true
		}
	}
	return false
}

func approvalMatchesPublish(a *store.Approval, kind, ns, name, semver string) bool {
	return derefStr(a.FormKind) == kind &&
		derefStr(a.FormNamespace) == ns &&
		derefStr(a.FormName) == name &&
		derefStr(a.FormVersion) == semver
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// --- version yanking -------------------------------------------------------

type yankRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) yankVersion(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	ctx := c.Request().Context()
	kind, ns, name, semver := c.Param("kind"), c.Param("ns"), c.Param("name"), c.Param("semver")

	p, err := s.store.GetPackage(ctx, kind, ns, name)
	if err != nil {
		return wrapNotFound(err, "package")
	}

	var req yankRequest
	if c.Request().ContentLength > 0 {
		if err := c.Bind(&req); err != nil {
			return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
		}
	}

	if err := s.store.YankVersion(ctx, p.ID, semver, req.Reason); err != nil {
		return wrapNotFound(err, "published version")
	}

	target := kind + "/" + ns + "/" + name + "@" + semver
	_ = s.store.AuditAppend(ctx, subject.UserID, "version.yank", target, nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "yanked", "version": semver})
}

func (s *Server) unYankVersion(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	ctx := c.Request().Context()
	kind, ns, name, semver := c.Param("kind"), c.Param("ns"), c.Param("name"), c.Param("semver")

	p, err := s.store.GetPackage(ctx, kind, ns, name)
	if err != nil {
		return wrapNotFound(err, "package")
	}

	if err := s.store.UnYankVersion(ctx, p.ID, semver); err != nil {
		return wrapNotFound(err, "yanked version")
	}

	target := kind + "/" + ns + "/" + name + "@" + semver
	_ = s.store.AuditAppend(ctx, subject.UserID, "version.unyank", target, nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "published", "version": semver})
}

// --- install tokens --------------------------------------------------------

type installTokenRequest struct {
	Kind   string `json:"kind"`
	Ns     string `json:"namespace"`
	Name   string `json:"name"`
	Semver string `json:"semver"`
}

type installTokenResponse struct {
	Token       string    `json:"token"`
	URL         string    `json:"url"`
	ExpiresAt   time.Time `json:"expires_at"`
	ArtifactURI string    `json:"artifact_uri"`
}

func (s *Server) createInstallToken(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	var req installTokenRequest
	if err := c.Bind(&req); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
	}
	p, err := s.store.GetPackage(c.Request().Context(), req.Kind, req.Ns, req.Name)
	if err != nil {
		return wrapNotFound(err, "package")
	}
	semver := req.Semver
	if semver == "" {
		semver = p.LatestVer
	}
	v, err := s.store.GetVersion(c.Request().Context(), p.ID, semver)
	if err != nil {
		return wrapNotFound(err, "version")
	}
	plain := uuid.NewString() + uuid.NewString()
	hash := sha256.Sum256([]byte(plain))
	hashHex := hex.EncodeToString(hash[:])
	_, exp, err := s.store.CreateInstallToken(c.Request().Context(),
		subject.UserID, v.ID, hashHex, 10*time.Minute)
	if err != nil {
		return err
	}
	target := req.Kind + "/" + req.Ns + "/" + req.Name + "@" + semver
	_ = s.store.AuditAppend(c.Request().Context(), subject.UserID, "install.token", target, nil)
	return c.JSON(http.StatusOK, installTokenResponse{
		Token:       plain,
		URL:         "/api/v1/install/" + plain,
		ExpiresAt:   exp,
		ArtifactURI: v.ArtifactURI,
	})
}

// --- install events --------------------------------------------------------

type reportInstallEventRequest struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Semver    string `json:"semver"` // optional — caller may not have a pinned version
	IDE       string `json:"ide"`
	Scope     string `json:"scope"`  // project | user
	Source    string `json:"source"` // install | sync
}

// validIDEs / validScopes / validSources mirror the CHECK constraints in
// migration 0008. We validate at the handler so a bad CLI build surfaces a
// 400 with a useful message instead of bubbling up a Postgres error.
var (
	validReportKinds   = map[string]bool{"mcp": true, "skill": true}
	validReportIDEs    = map[string]bool{"cursor": true, "codex": true, "claude": true, "copilot": true}
	validReportScopes  = map[string]bool{"project": true, "user": true}
	validReportSources = map[string]bool{"install": true, "sync": true}
)

// reportInstallEvent records one successful CLI install/sync write into
// the user's IDE config. The CLI is fire-and-forget on this endpoint, so
// we keep the request shape forgiving (missing semver → null version_id)
// and return a flat 200 on success so caller can ignore the body.
func (s *Server) reportInstallEvent(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	var req reportInstallEventRequest
	if err := c.Bind(&req); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
	}
	if !validReportKinds[req.Kind] {
		return commonerrors.New(commonerrors.CodeBadRequest, "kind must be mcp or skill; got "+req.Kind)
	}
	if !validReportIDEs[req.IDE] {
		return commonerrors.New(commonerrors.CodeBadRequest, "unknown ide: "+req.IDE)
	}
	if !validReportScopes[req.Scope] {
		return commonerrors.New(commonerrors.CodeBadRequest, "scope must be project or user; got "+req.Scope)
	}
	if !validReportSources[req.Source] {
		return commonerrors.New(commonerrors.CodeBadRequest, "source must be install or sync; got "+req.Source)
	}

	ctx := c.Request().Context()
	pkg, err := s.store.GetPackage(ctx, req.Kind, req.Namespace, req.Name)
	if err != nil {
		return wrapNotFound(err, "package")
	}

	// version_id is best-effort. The CLI sends the semver it just
	// installed, but the corresponding row could be yanked between the
	// install and this report — we don't want a yanked-version race to
	// poison the telemetry signal, so we just leave version_id NULL when
	// we can't resolve it.
	var versionID *string
	if req.Semver != "" {
		if v, err := s.store.GetVersion(ctx, pkg.ID, req.Semver); err == nil {
			versionID = &v.ID
		}
	}

	if err := s.store.InsertInstallEvent(ctx, store.InstallEventInput{
		UserID:    subject.UserID,
		PackageID: pkg.ID,
		VersionID: versionID,
		Kind:      req.Kind,
		IDE:       req.IDE,
		Scope:     req.Scope,
		Source:    req.Source,
	}); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "record install event")
	}
	return c.JSON(http.StatusOK, echo.Map{"status": "ok"})
}

func (s *Server) consumeInstallToken(c echo.Context) error {
	plain := c.Param("token")
	hash := sha256.Sum256([]byte(plain))
	hashHex := hex.EncodeToString(hash[:])
	versionID, err := s.store.ConsumeInstallToken(c.Request().Context(), hashHex)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeNotFound, "token invalid or expired")
	}
	v, err := s.store.GetVersionByID(c.Request().Context(), versionID)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeNotFound, "version vanished")
	}
	key, err := s3KeyFromURI(v.ArtifactURI, s.obj.Bucket())
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "decode artifact uri")
	}
	dl, err := s.obj.PresignGet(c.Request().Context(), key, 5*time.Minute)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeInternal, "presign get")
	}
	return c.Redirect(http.StatusFound, dl)
}

// --- subscriptions ---------------------------------------------------------
//
// A subscription is a (user, package, ide) tuple. The CLI's `kai sync`
// asks for "everything I'm subscribed to" and reconciles its local IDE
// configs against that list. M1 limits subscriptions to internal packages
// the user can already see; M2 will gate them on team membership.

type subscriptionDTO struct {
	Kind         string    `json:"kind"`
	Namespace    string    `json:"namespace"`
	Name         string    `json:"name"`
	IDE          string    `json:"ide"`
	LatestVer    string    `json:"latest_version"`
	SubscribedAt time.Time `json:"subscribed_at"`
}

func (s *Server) listMySubscriptions(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	subs, err := s.store.ListSubscriptionsForUser(c.Request().Context(), subject.UserID)
	if err != nil {
		return err
	}
	out := make([]subscriptionDTO, 0, len(subs))
	for _, d := range subs {
		out = append(out, subscriptionDTO{
			Kind: d.Kind, Namespace: d.Namespace, Name: d.Name,
			IDE: d.IDE, LatestVer: d.LatestVer, SubscribedAt: d.CreatedAt,
		})
	}
	return c.JSON(http.StatusOK, echo.Map{"subscriptions": out})
}

// validIDE matches the CHECK constraint on subscriptions.ide.
func validIDE(ide string) bool {
	switch ide {
	case "cursor", "codex", "claude", "copilot", "any":
		return true
	}
	return false
}

// readIDE accepts the IDE either from the JSON body {"ide": "..."} or the
// `?ide=` query parameter. Defaults to "any" so a no-arg subscribe reaches
// every IDE the user runs.
func readIDE(c echo.Context) (string, error) {
	if q := c.QueryParam("ide"); q != "" {
		if !validIDE(q) {
			return "", commonerrors.New(commonerrors.CodeBadRequest, "invalid ide: "+q)
		}
		return q, nil
	}
	var body struct {
		IDE string `json:"ide"`
	}
	if c.Request().ContentLength > 0 {
		if err := c.Bind(&body); err != nil {
			return "", commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
		}
	}
	if body.IDE == "" {
		return "any", nil
	}
	if !validIDE(body.IDE) {
		return "", commonerrors.New(commonerrors.CodeBadRequest, "invalid ide: "+body.IDE)
	}
	return body.IDE, nil
}

func (s *Server) subscribePackage(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	ide, err := readIDE(c)
	if err != nil {
		return err
	}
	pkg, err := s.store.GetPackage(c.Request().Context(),
		c.Param("kind"), c.Param("ns"), c.Param("name"))
	if err != nil {
		return wrapNotFound(err, "package")
	}
	if err := s.store.AddSubscription(c.Request().Context(),
		subject.UserID, pkg.ID, ide); err != nil {
		return err
	}
	target := pkg.Kind + "/" + pkg.Namespace + "/" + pkg.Name
	_ = s.store.AuditAppend(c.Request().Context(), subject.UserID,
		"subscription.add", target+"["+ide+"]", nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "subscribed", "ide": ide})
}

func (s *Server) unsubscribePackage(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	ide, err := readIDE(c)
	if err != nil {
		return err
	}
	pkg, err := s.store.GetPackage(c.Request().Context(),
		c.Param("kind"), c.Param("ns"), c.Param("name"))
	if err != nil {
		return wrapNotFound(err, "package")
	}
	removed, err := s.store.RemoveSubscription(c.Request().Context(),
		subject.UserID, pkg.ID, ide)
	if err != nil {
		return err
	}
	target := pkg.Kind + "/" + pkg.Namespace + "/" + pkg.Name
	_ = s.store.AuditAppend(c.Request().Context(), subject.UserID,
		"subscription.remove", target+"["+ide+"]", nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "unsubscribed", "removed": removed, "ide": ide})
}

// --- teams -----------------------------------------------------------------

type createTeamRequest struct {
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
}

func (s *Server) createTeam(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	var req createTeamRequest
	if err := c.Bind(&req); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
	}
	if req.Slug == "" {
		return commonerrors.New(commonerrors.CodeBadRequest, "slug required")
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Slug
	}
	t, err := s.store.CreateTeam(c.Request().Context(), req.Slug, req.DisplayName)
	if err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeConflict, "team slug already exists")
	}
	// Creator becomes owner.
	_ = s.store.AddTeamMember(c.Request().Context(), t.ID, subject.UserID, "owner")
	_ = s.store.AuditAppend(c.Request().Context(), subject.UserID, "team.create", t.Slug, nil)
	return c.JSON(http.StatusCreated, t)
}

func (s *Server) listTeams(c echo.Context) error {
	teams, err := s.store.ListTeams(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"teams": teams})
}

func (s *Server) getTeam(c echo.Context) error {
	t, err := s.store.GetTeamBySlug(c.Request().Context(), c.Param("slug"))
	if err != nil {
		return wrapNotFound(err, "team")
	}
	return c.JSON(http.StatusOK, t)
}

func (s *Server) listTeamMembers(c echo.Context) error {
	t, err := s.store.GetTeamBySlug(c.Request().Context(), c.Param("slug"))
	if err != nil {
		return wrapNotFound(err, "team")
	}
	members, err := s.store.ListTeamMembers(c.Request().Context(), t.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"members": members})
}

type addMemberRequest struct {
	Role string `json:"role"` // member, maintainer, owner
}

func (s *Server) addTeamMember(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	ctx := c.Request().Context()

	t, err := s.store.GetTeamBySlug(ctx, c.Param("slug"))
	if err != nil {
		return wrapNotFound(err, "team")
	}

	var req addMemberRequest
	if c.Request().ContentLength > 0 {
		if err := c.Bind(&req); err != nil {
			return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode body")
		}
	}
	if req.Role == "" {
		req.Role = "member"
	}
	if req.Role != "member" && req.Role != "maintainer" && req.Role != "owner" {
		return commonerrors.New(commonerrors.CodeBadRequest, "role must be member, maintainer, or owner")
	}

	targetUserID := c.Param("user_id")
	if err := s.store.AddTeamMember(ctx, t.ID, targetUserID, req.Role); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "add member failed")
	}

	_ = s.store.AuditAppend(ctx, subject.UserID, "team.add_member", t.Slug+"/"+targetUserID, nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "added", "role": req.Role})
}

func (s *Server) removeTeamMember(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	ctx := c.Request().Context()

	t, err := s.store.GetTeamBySlug(ctx, c.Param("slug"))
	if err != nil {
		return wrapNotFound(err, "team")
	}

	targetUserID := c.Param("user_id")
	removed, err := s.store.RemoveTeamMember(ctx, t.ID, targetUserID)
	if err != nil {
		return err
	}

	_ = s.store.AuditAppend(ctx, subject.UserID, "team.remove_member", t.Slug+"/"+targetUserID, nil)
	return c.JSON(http.StatusOK, echo.Map{"status": "removed", "removed": removed})
}

func (s *Server) listMyTeams(c echo.Context) error {
	subject := commonauth.MustFromContext(c.Request().Context())
	teams, err := s.store.ListTeamsForUser(c.Request().Context(), subject.UserID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"teams": teams})
}

// --- Feishu approval webhook -----------------------------------------------
//
// The webhook path is best-effort under the pull-only flow (migration 0007).
// publish-time polling is authoritative; webhook callbacks just save the
// caller a round-trip to Feishu on the *next* publish retry. Because the
// version row doesn't exist yet at this point in the pull flow, we only
// touch the approvals table — version state transitions happen inside
// publishWithApproval when the user retries.

func (s *Server) feishuWebhook(c echo.Context) error {
	if s.feishu == nil {
		return commonerrors.New(commonerrors.CodeNotFound, "feishu not configured")
	}

	var env feishu.EventEnvelope
	if err := c.Bind(&env); err != nil {
		return commonerrors.Wrap(err, commonerrors.CodeBadRequest, "decode event")
	}

	// URL verification handshake — Feishu sends this once when registering
	// the callback URL. We echo back the challenge value.
	if env.Type == "url_verification" {
		return c.JSON(http.StatusOK, echo.Map{"challenge": env.Challenge})
	}

	// Validate the event token matches our app's verification token.
	if !s.feishu.VerifyEventToken(env.Token) {
		return commonerrors.New(commonerrors.CodeUnauthorized, "invalid event token")
	}

	if env.Event == nil || env.Event.Type != "approval_instance" {
		return c.JSON(http.StatusOK, echo.Map{"status": "ignored"})
	}

	ctx := c.Request().Context()
	instanceCode := env.Event.InstanceCode

	switch env.Event.Status {
	case "APPROVED":
		if err := s.store.MarkApprovalApproved(ctx, instanceCode); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return c.JSON(http.StatusOK, echo.Map{"status": "no_op"})
			}
			return commonerrors.Wrap(err, commonerrors.CodeInternal, "mark approval approved")
		}
		_ = s.store.AuditAppend(ctx, "", "approval.approved", instanceCode, nil)

	case "REJECTED", "CANCELED", "DELETED":
		if err := s.store.MarkApprovalRejected(ctx, instanceCode); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return c.JSON(http.StatusOK, echo.Map{"status": "no_op"})
			}
			return commonerrors.Wrap(err, commonerrors.CodeInternal, "mark approval rejected")
		}
		_ = s.store.AuditAppend(ctx, "", "approval.rejected", instanceCode, nil)

	default:
		// PENDING or other transient statuses — acknowledge without action.
	}

	return c.JSON(http.StatusOK, echo.Map{"status": "ok"})
}

// buildApprovalForm constructs the Feishu form JSON for an approval
// instance. Widget IDs come from the live template (resolved at startup
// into FieldMap) — Feishu auto-generates them and they can't be set in
// the admin UI, so any hard-coded id would only happen to work until
// the template is rebuilt.
//
// The radioV2 "物料类型" field is special: its submitted value must be
// the option *key* the template defines (something like
// "mp2as26r-22tnphn7koq-0"), NOT the raw "mcp" string. The FieldMap's
// KindValueByCanonical map handles the translation. Returns an error if
// FieldMap doesn't recognize `kind` — that means the operator removed
// the MCP or Skill option from the radio.
func buildApprovalForm(fm *feishu.FieldMap, kind, ns, name, semver, email, description string) (string, error) {
	kindValue, ok := fm.KindValueByCanonical[kind]
	if !ok {
		return "", commonerrors.New(commonerrors.CodeInternal,
			"feishu template '物料类型' radio is missing an option for kind="+kind)
	}
	fields := []map[string]string{
		{"id": fm.KindWidgetID, "type": "radioV2", "value": kindValue},
		{"id": fm.NamespaceWidgetID, "type": "input", "value": ns},
		{"id": fm.NameWidgetID, "type": "input", "value": name},
		{"id": fm.VersionWidgetID, "type": "input", "value": semver},
		{"id": fm.PublisherWidgetID, "type": "input", "value": email},
		{"id": fm.DescriptionWidgetID, "type": "textarea", "value": description},
	}
	b, _ := json.Marshal(fields)
	return string(b), nil
}

// --- middleware ------------------------------------------------------------

func (s *Server) requireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		hdr := c.Request().Header.Get("Authorization")
		if hdr == "" {
			return commonerrors.New(commonerrors.CodeUnauthorized, "missing Authorization header")
		}
		sub, err := s.auth.VerifyBearer(c.Request().Context(), hdr)
		if err != nil {
			return commonerrors.Wrap(err, commonerrors.CodeUnauthorized, "invalid token")
		}
		c.SetRequest(c.Request().WithContext(commonauth.WithSubject(c.Request().Context(), sub)))
		return next(c)
	}
}

// --- helpers ---------------------------------------------------------------

func renderError(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	if e, ok := commonerrors.As(err); ok {
		_ = c.JSON(e.HTTPStatus(), e)
		return
	}
	var he *echo.HTTPError
	if errors.As(err, &he) {
		msg, _ := he.Message.(string)
		_ = c.JSON(he.Code, commonerrors.New(commonerrors.Code(http.StatusText(he.Code)), msg))
		return
	}
	_ = c.JSON(http.StatusInternalServerError, commonerrors.New(commonerrors.CodeInternal, err.Error()))
}

func wrapNotFound(err error, what string) error {
	if errors.Is(err, store.ErrNotFound) {
		return commonerrors.New(commonerrors.CodeNotFound, what+" not found")
	}
	return err
}

func s3KeyFromURI(uri, bucket string) (string, error) {
	prefix := "s3://" + bucket + "/"
	key, ok := strings.CutPrefix(uri, prefix)
	if !ok {
		return "", errors.New("artifact uri does not match bucket")
	}
	return key, nil
}
