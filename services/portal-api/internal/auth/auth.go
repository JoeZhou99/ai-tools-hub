// Package auth implements OIDC integration for portal-api.
//
// Three login modes are supported:
//
//  1. Feishu (production): the browser bounces off open.feishu.cn for an
//     OAuth authorization-code exchange. Returns user_access_token +
//     refresh_token; we keep the refresh token encrypted in the users row
//     and use it to silently renew the session before the JWT expires.
//
//  2. Real OIDC (legacy / other corporate IdPs). Device-code flow.
//
//  3. Dev mode (local docker-compose). When AUTH_MODE=dev, the API trusts a
//     static bearer "dev:<email>:<name>" pattern, upserts the user, and
//     returns the same session token shape.
//
// The session token is a self-contained, signed JWT (HS256) carrying
// user_id, email, and exp. Short-lived (1h); the silent-refresh path is
// the recommended way to extend.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	commonauth "github.com/org/ai-tools-hub/packages/go-common/auth"
	commoncrypto "github.com/org/ai-tools-hub/packages/go-common/crypto"
	"github.com/org/ai-tools-hub/services/portal-api/internal/store"
)

type Mode string

const (
	ModeOIDC   Mode = "oidc"
	ModeDev    Mode = "dev"
	ModeFeishu Mode = "feishu"
)

// FeishuOAuth is the narrow surface auth needs from the feishu client.
// Two flows: initial code exchange and refresh.
type FeishuOAuth interface {
	AuthorizeURL(redirectURI, state string) string
	ExchangeCodeForUser(ctx context.Context, code, redirectURI string) (*FeishuUser, error)
	RefreshUserToken(ctx context.Context, refreshToken string) (*FeishuUser, error)
}

// FeishuUser is the shape auth needs from a successful OAuth exchange.
// Mirrors feishu.OAuthUserInfo to avoid importing the feishu package here.
type FeishuUser struct {
	OpenID    string
	UnionID   string
	UserID    string
	Email     string
	Name      string
	AvatarURL string

	AccessToken      string
	RefreshToken     string
	ExpiresIn        int
	RefreshExpiresIn int
}

type Config struct {
	Mode               Mode
	IssuerURL          string
	ClientID           string
	ClientSecret       string
	SessionSecret      []byte // HS256 signing key
	SessionTTL         time.Duration
	FeishuRedirectURI  string      // exact match with the URI registered on open.feishu.cn
	FeishuOAuthClient  FeishuOAuth // nil disables /auth/feishu/* routes
	PortalWebURL       string      // origin of portal-web (for /cli/authorize device-code verification page)
}

type Service struct {
	cfg    Config
	store  *store.Store
	cipher *commoncrypto.Cipher // seals refresh tokens before they hit Postgres
}

func New(cfg Config, st *store.Store) (*Service, error) {
	if cfg.SessionTTL == 0 {
		cfg.SessionTTL = time.Hour
	}
	if cfg.Mode == "" {
		cfg.Mode = ModeOIDC
	}
	// Distinct HKDF `info` keeps this key isolated from anything else we
	// might derive from SESSION_SECRET later.
	cipher, err := commoncrypto.New(cfg.SessionSecret, "portal-api:refresh-token:v1")
	if err != nil {
		return nil, fmt.Errorf("refresh-token cipher: %w", err)
	}
	return &Service{cfg: cfg, store: st, cipher: cipher}, nil
}

// FeishuEnabled reports whether the /auth/feishu/* flow is wired.
func (s *Service) FeishuEnabled() bool {
	return s.cfg.FeishuOAuthClient != nil && s.cfg.FeishuRedirectURI != ""
}

// FeishuAuthorizeURL builds the URL the browser should be 302'd to. Caller
// generates and stores `state`.
func (s *Service) FeishuAuthorizeURL(state string) string {
	return s.cfg.FeishuOAuthClient.AuthorizeURL(s.cfg.FeishuRedirectURI, state)
}

// FeishuLogin completes the OAuth code exchange and issues a session JWT.
// Returns the persisted user row alongside the token so the HTTP layer can
// populate a friendly cookie (display name, avatar) without a second query.
func (s *Service) FeishuLogin(ctx context.Context, code string) (*SessionToken, *store.User, error) {
	if !s.FeishuEnabled() {
		return nil, nil, errors.New("feishu oauth not configured")
	}
	info, err := s.cfg.FeishuOAuthClient.ExchangeCodeForUser(ctx, code, s.cfg.FeishuRedirectURI)
	if err != nil {
		return nil, nil, fmt.Errorf("feishu exchange: %w", err)
	}
	return s.applyFeishuLogin(ctx, info, true)
}

// FeishuRefresh swaps a stored refresh_token for a fresh session JWT,
// rotating the refresh material in the DB. Returns nil, nil if the user
// has no refresh token on file (caller must redirect to the login page).
func (s *Service) FeishuRefresh(ctx context.Context, userID string) (*SessionToken, *store.User, error) {
	if !s.FeishuEnabled() {
		return nil, nil, errors.New("feishu oauth not configured")
	}
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("load user: %w", err)
	}
	if len(u.RefreshTokenEncrypted) == 0 {
		return nil, u, errors.New("no refresh token on file")
	}
	plain, err := s.cipher.Open(u.RefreshTokenEncrypted)
	if err != nil {
		return nil, u, fmt.Errorf("open refresh token: %w", err)
	}
	info, err := s.cfg.FeishuOAuthClient.RefreshUserToken(ctx, string(plain))
	if err != nil {
		return nil, u, fmt.Errorf("feishu refresh: %w", err)
	}
	return s.applyFeishuLogin(ctx, info, false)
}

// applyFeishuLogin is the shared tail of FeishuLogin and FeishuRefresh.
// `firstTimeBootstrap=true` lets us optionally promote the first user to
// admin on initial login but not on every refresh.
func (s *Service) applyFeishuLogin(ctx context.Context, info *FeishuUser, firstTimeBootstrap bool) (*SessionToken, *store.User, error) {
	name := info.Name
	if name == "" {
		name = info.Email
	}
	if name == "" {
		name = info.OpenID
	}

	var refreshEnc []byte
	var refreshExp time.Time
	if info.RefreshToken != "" {
		sealed, err := s.cipher.Seal([]byte(info.RefreshToken))
		if err != nil {
			return nil, nil, fmt.Errorf("seal refresh token: %w", err)
		}
		refreshEnc = sealed
		if info.RefreshExpiresIn > 0 {
			refreshExp = time.Now().Add(time.Duration(info.RefreshExpiresIn) * time.Second)
		}
	}

	u, err := s.store.UpsertUserByFeishu(ctx, store.FeishuIdentity{
		OpenID:                info.OpenID,
		UnionID:               info.UnionID,
		UserID:                info.UserID,
		Email:                 info.Email,
		DisplayName:           name,
		AvatarURL:             info.AvatarURL,
		RefreshTokenEncrypted: refreshEnc,
		RefreshTokenExpiresAt: refreshExp,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("upsert user: %w", err)
	}

	if firstTimeBootstrap {
		promoted, err := s.store.PromoteFirstAdmin(ctx, u.ID)
		if err == nil && promoted {
			u.IsAdmin = true
		}
	}

	tok, err := s.issueSessionToken(u)
	if err != nil {
		return nil, nil, err
	}
	return tok, u, nil
}

// issueSessionToken builds and signs a JWT for the given user row.
func (s *Service) issueSessionToken(u *store.User) (*SessionToken, error) {
	exp := time.Now().Add(s.cfg.SessionTTL)
	tok, err := s.signJWT(map[string]any{
		"sub":   u.ID,
		"email": u.Email,
		"name":  u.DisplayName,
		"admin": u.IsAdmin,
		"iat":   time.Now().Unix(),
		"exp":   exp.Unix(),
	})
	if err != nil {
		return nil, err
	}
	return &SessionToken{
		AccessToken: tok,
		TokenType:   "Bearer",
		ExpiresAt:   exp,
		UserID:      u.ID,
		Email:       u.Email,
	}, nil
}

// IssueSessionTokenForUser is the public form of issueSessionToken; used by
// the device-code path which already has a verified User row in hand.
func (s *Service) IssueSessionTokenForUser(u *store.User) (*SessionToken, error) {
	return s.issueSessionToken(u)
}

// DeviceCode is the response payload for POST /auth/device/code.
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// IssueDeviceCode kicks off a device-code flow.
//
// Dev mode: we synthesize a code and immediately exchange against it (the
// CLI's `--dev-email` flag bypasses the human step).
//
// Feishu mode: we synthesize a code, present a portal-web verification URL
// (/cli/authorize?device_code=...&user_code=...) that the user opens in a
// browser. The page completes a normal Feishu OAuth login if needed, then
// posts to /auth/device/bind which moves the code from "pending" to "bound".
// The CLI polls ExchangeDeviceCode until the binding lands.
func (s *Service) IssueDeviceCode(ctx context.Context) (*DeviceCode, error) {
	dc := uuid.NewString()
	// 8-char user code is short enough to read aloud + retype, long enough
	// that brute-forcing through the bind endpoint is impractical.
	uc := strings.ToUpper(strings.ReplaceAll(uuid.NewString()[0:9], "-", ""))[:8]
	devPending.Store(dc, uc)

	verificationURI := s.cfg.PortalWebURL + "/cli/authorize"
	if s.cfg.PortalWebURL == "" {
		// Dev fallback (legacy behaviour).
		verificationURI = "http://localhost:8080/auth/device/dev"
	}
	return &DeviceCode{
		DeviceCode:      dc,
		UserCode:        uc,
		VerificationURI: verificationURI,
		// Verification-URI-complete is convention from OAuth device flow
		// RFC8628 §3.3.1: a single link the user can open without retyping.
		VerificationURIComplete: verificationURI + "?device_code=" + dc + "&user_code=" + uc,
		ExpiresIn:               600,
		Interval:                2,
	}, nil
}

// ExchangeDeviceCode swaps a device_code for a session token.
//
// Dev mode: requires the CLI to send `email` and `display_name` in the body
// (the kai login command supports `--dev-email`). We upsert the user and
// hand back a freshly minted JWT.
type ExchangeRequest struct {
	DeviceCode  string `json:"device_code"`
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
}

type SessionToken struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
	UserID      string    `json:"user_id"`
	Email       string    `json:"email"`
}

func (s *Service) ExchangeDeviceCode(ctx context.Context, req ExchangeRequest) (*SessionToken, error) {
	if s.cfg.Mode != ModeDev {
		// In Feishu mode the device-code flow runs through the browser-bound
		// confirmation page (see /cli/authorize). The CLI is then expected
		// to poll this endpoint until the binding lands.
		bound, ok := devBound.Load(req.DeviceCode)
		if !ok {
			return nil, errors.New("authorization_pending")
		}
		devBound.Delete(req.DeviceCode)
		devPending.Delete(req.DeviceCode)
		userID := bound.(string)
		u, err := s.store.GetUserByID(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("load bound user: %w", err)
		}
		return s.issueSessionToken(u)
	}
	if _, ok := devPending.Load(req.DeviceCode); !ok {
		return nil, errors.New("unknown device_code")
	}
	devPending.Delete(req.DeviceCode)
	if req.Email == "" {
		req.Email = "dev@local"
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Email
	}
	u, err := s.store.UpsertUser(ctx, req.Email, req.DisplayName)
	if err != nil {
		return nil, fmt.Errorf("upsert user: %w", err)
	}
	return s.issueSessionToken(u)
}

// BindDeviceCode is called by the browser after the user has authenticated
// (Feishu/OIDC) and confirmed the user_code shown by kai. We map the
// device_code to the authenticated user; the CLI's next poll will pick it up.
func (s *Service) BindDeviceCode(ctx context.Context, deviceCode, userCode, userID string) error {
	pending, ok := devPending.Load(deviceCode)
	if !ok {
		return errors.New("unknown device_code")
	}
	if pending.(string) != userCode {
		return errors.New("user_code mismatch")
	}
	devBound.Store(deviceCode, userID)
	return nil
}

// VerifyBearer validates the JWT and returns the platform Subject.
func (s *Service) VerifyBearer(ctx context.Context, header string) (*commonauth.Subject, error) {
	tok, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return nil, errors.New("missing bearer prefix")
	}
	claims, err := s.verifyJWT(tok)
	if err != nil {
		return nil, err
	}
	sub, _ := claims["sub"].(string)
	email, _ := claims["email"].(string)
	name, _ := claims["name"].(string)
	admin, _ := claims["admin"].(bool)
	if sub == "" {
		return nil, errors.New("missing sub claim")
	}
	return &commonauth.Subject{
		UserID:  sub,
		Email:   email,
		Name:    name,
		IsAdmin: admin,
	}, nil
}

// --- minimal HS256 JWT (no third-party dep) ----------------------------------

func (s *Service) signJWT(claims map[string]any) (string, error) {
	header := map[string]string{"alg": "HS256", "typ": "JWT"}
	hb, _ := json.Marshal(header)
	cb, _ := json.Marshal(claims)
	signing := b64(hb) + "." + b64(cb)
	mac := hmac.New(sha256.New, s.cfg.SessionSecret)
	mac.Write([]byte(signing))
	return signing + "." + b64(mac.Sum(nil)), nil
}

func (s *Service) verifyJWT(tok string) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed jwt")
	}
	signing := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, s.cfg.SessionSecret)
	mac.Write([]byte(signing))
	want := b64(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return nil, errors.New("bad signature")
	}
	cb, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode claims: %w", err)
	}
	claims := map[string]any{}
	if err := json.Unmarshal(cb, &claims); err != nil {
		return nil, err
	}
	if expFloat, ok := claims["exp"].(float64); ok {
		if int64(expFloat) < time.Now().Unix() {
			return nil, errors.New("token expired")
		}
	}
	return claims, nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
