package feishu

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// AuthorizeURL builds the URL the browser is redirected to so the user can
// approve the app on Feishu's side. `state` is an opaque value we generate
// and verify on the callback to defend against CSRF; `redirectURI` MUST
// exactly match one of the redirect URIs registered for the app on the
// Feishu open platform (path, scheme, port included).
//
// Reference: https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/authentication-management/access-token/web-application-login
func (c *Client) AuthorizeURL(redirectURI, state string) string {
	q := url.Values{}
	q.Set("app_id", c.appID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("state", state)
	return "https://open.feishu.cn/open-apis/authen/v1/authorize?" + q.Encode()
}

// OAuthUserInfo is the subset of /authen/v1/user_info we care about, plus
// the user_access_token refresh material so the caller can keep the session
// alive without forcing a re-login.
type OAuthUserInfo struct {
	OpenID    string
	UnionID   string
	UserID    string // short tenant-scoped user_id; used for legacy admin tooling
	Email     string // enterprise_email preferred, falls back to email; may be empty if scope not granted
	Name      string
	AvatarURL string

	// Refresh material. RefreshToken may be empty if the app wasn't granted
	// `offline_access` (or equivalent). When non-empty, ExpiresAt is the
	// access_token expiry; RefreshExpiresAt is the refresh_token expiry
	// (typically 30 days for Feishu).
	AccessToken      string
	RefreshToken     string
	ExpiresIn        int
	RefreshExpiresIn int
}

type oauthTokenResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		AccessToken      string `json:"access_token"`
		TokenType        string `json:"token_type"`
		ExpiresIn        int    `json:"expires_in"`
		RefreshToken     string `json:"refresh_token"`
		RefreshExpiresIn int    `json:"refresh_expires_in"`
	} `json:"data"`
}

type oauthUserInfoResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		OpenID          string `json:"open_id"`
		UnionID         string `json:"union_id"`
		UserID          string `json:"user_id"`
		Email           string `json:"email"`
		EnterpriseEmail string `json:"enterprise_email"`
		Name            string `json:"name"`
		AvatarURL       string `json:"avatar_url"`
	} `json:"data"`
}

// ExchangeCodeForUser performs the code → user_access_token → user_info
// dance and returns everything the auth layer needs to persist a session.
//
// We surface refresh material (token + TTLs) so the caller can store it for
// silent refresh. Email may come back empty when the app lacks the email
// scope; the auth layer falls back to a synthetic placeholder rather than
// failing — open_id is the real identity.
func (c *Client) ExchangeCodeForUser(ctx context.Context, code, redirectURI string) (*OAuthUserInfo, error) {
	tokenPayload := map[string]string{
		"grant_type":   "authorization_code",
		"code":         code,
		"redirect_uri": redirectURI,
	}
	var tr oauthTokenResp
	if err := c.doJSON(ctx, http.MethodPost,
		baseURL+"/authen/v1/oidc/access_token", tokenPayload, &tr); err != nil {
		return nil, fmt.Errorf("feishu oauth token: %w", err)
	}
	if tr.Code != 0 || tr.Data.AccessToken == "" {
		return nil, fmt.Errorf("feishu oauth token: code=%d msg=%s", tr.Code, tr.Msg)
	}

	info, err := c.fetchUserInfo(ctx, tr.Data.AccessToken)
	if err != nil {
		return nil, err
	}
	info.AccessToken = tr.Data.AccessToken
	info.RefreshToken = tr.Data.RefreshToken
	info.ExpiresIn = tr.Data.ExpiresIn
	info.RefreshExpiresIn = tr.Data.RefreshExpiresIn
	return info, nil
}

// RefreshUserToken exchanges a refresh_token for a fresh user_access_token
// (and a rotated refresh_token, per OIDC best practice). Also re-fetches
// user_info so we pick up any rename/avatar change on the Feishu side.
//
// Reference: POST /authen/v1/oidc/refresh_access_token
func (c *Client) RefreshUserToken(ctx context.Context, refreshToken string) (*OAuthUserInfo, error) {
	payload := map[string]string{
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
	}
	var tr oauthTokenResp
	if err := c.doJSON(ctx, http.MethodPost,
		baseURL+"/authen/v1/oidc/refresh_access_token", payload, &tr); err != nil {
		return nil, fmt.Errorf("feishu refresh: %w", err)
	}
	if tr.Code != 0 || tr.Data.AccessToken == "" {
		return nil, fmt.Errorf("feishu refresh: code=%d msg=%s", tr.Code, tr.Msg)
	}

	info, err := c.fetchUserInfo(ctx, tr.Data.AccessToken)
	if err != nil {
		return nil, err
	}
	info.AccessToken = tr.Data.AccessToken
	info.RefreshToken = tr.Data.RefreshToken
	info.ExpiresIn = tr.Data.ExpiresIn
	info.RefreshExpiresIn = tr.Data.RefreshExpiresIn
	return info, nil
}

func (c *Client) fetchUserInfo(ctx context.Context, userAccessToken string) (*OAuthUserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		baseURL+"/authen/v1/user_info", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+userAccessToken)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("feishu user_info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("feishu user_info: status %d body=%s", resp.StatusCode, string(body))
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("feishu user_info read: %w", err)
	}
	var ur oauthUserInfoResp
	if err := json.Unmarshal(raw, &ur); err != nil {
		return nil, fmt.Errorf("feishu user_info decode: %w", err)
	}
	if ur.Code != 0 || ur.Data.OpenID == "" {
		return nil, fmt.Errorf("feishu user_info: code=%d msg=%s", ur.Code, ur.Msg)
	}

	email := ur.Data.EnterpriseEmail
	if email == "" {
		email = ur.Data.Email
	}
	return &OAuthUserInfo{
		OpenID:    ur.Data.OpenID,
		UnionID:   ur.Data.UnionID,
		UserID:    ur.Data.UserID,
		Email:     email,
		Name:      ur.Data.Name,
		AvatarURL: ur.Data.AvatarURL,
	}, nil
}
