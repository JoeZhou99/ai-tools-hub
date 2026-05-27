// Package feishu provides a minimal HTTP client for the Feishu (Lark) Open API.
//
// It uses only net/http and encoding/json — no third-party dependencies.
// The client manages tenant_access_token caching with automatic refresh
// and exposes methods for the approval workflow (create definition, create
// instance, get instance, lookup user by email).
package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const baseURL = "https://open.feishu.cn/open-apis"

// Config holds the credentials for a Feishu custom app.
type Config struct {
	AppID             string
	AppSecret         string
	VerificationToken string // from the event subscription page; used to validate webhooks
}

// Client is a Feishu Open API client. A nil *Client is safe to call
// Enabled() on and will return false.
type Client struct {
	appID             string
	appSecret         string
	verificationToken string
	http              *http.Client

	mu           sync.Mutex
	accessToken  string
	tokenExpires time.Time
}

// New returns a configured client, or nil if cfg.AppID is empty (feature
// flag off). Callers should check Enabled() before calling API methods.
func New(cfg Config) *Client {
	if cfg.AppID == "" {
		return nil
	}
	return &Client{
		appID:             cfg.AppID,
		appSecret:         cfg.AppSecret,
		verificationToken: cfg.VerificationToken,
		http:              &http.Client{Timeout: 15 * time.Second},
	}
}

// Enabled reports whether the Feishu integration is active.
func (c *Client) Enabled() bool { return c != nil && c.appID != "" }

// VerifyEventToken checks whether the token in an inbound webhook matches
// the app's verification token.
func (c *Client) VerifyEventToken(token string) bool {
	return c.verificationToken != "" && token == c.verificationToken
}

// ---------------------------------------------------------------------------
// Token management
// ---------------------------------------------------------------------------

type tokenResponse struct {
	Code              int    `json:"code"`
	Msg               string `json:"msg"`
	TenantAccessToken string `json:"tenant_access_token"`
	Expire            int    `json:"expire"` // seconds
}

// ensureToken returns a valid tenant_access_token, fetching a new one if
// the cached token has expired or will expire within 60 seconds.
func (c *Client) ensureToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessToken != "" && time.Now().Add(60*time.Second).Before(c.tokenExpires) {
		return c.accessToken, nil
	}

	body, _ := json.Marshal(map[string]string{
		"app_id":     c.appID,
		"app_secret": c.appSecret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		baseURL+"/auth/v3/tenant_access_token/internal", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("feishu token request: %w", err)
	}
	defer resp.Body.Close()

	var tr tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", fmt.Errorf("feishu token decode: %w", err)
	}
	if tr.Code != 0 || tr.TenantAccessToken == "" {
		return "", fmt.Errorf("feishu token error: code=%d msg=%s", tr.Code, tr.Msg)
	}

	c.accessToken = tr.TenantAccessToken
	c.tokenExpires = time.Now().Add(time.Duration(tr.Expire) * time.Second)
	return c.accessToken, nil
}

// ---------------------------------------------------------------------------
// Approval definition (one-time setup)
// ---------------------------------------------------------------------------

// ApprovalDefinition describes the form and workflow for a Feishu approval.
type ApprovalDefinition struct {
	Name     string         // human-readable, e.g. "AI Tools Hub - Package Publish"
	FormJSON string         // JSON array of form controls
	Nodes    []ApprovalNode // workflow nodes (between implicit START/END)
}

// ApprovalNode is a single approval step.
type ApprovalNode struct {
	ID           string // unique within the definition, e.g. "approve_node"
	Name         string // display name
	Type         string // "AND" (all must approve), "OR" (any), "SEQUENTIAL"
	ApproverType string // "Free" (caller specifies), "Personal" (fixed user), etc.
}

type approvalCreateResponse struct {
	Code int `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		ApprovalCode string `json:"approval_code"`
		ApprovalID   string `json:"approval_id"`
	} `json:"data"`
}

// CreateApprovalDefinition registers a new approval template in Feishu.
// The returned approval_code is needed when creating instances.
//
// WARNING: Definitions created via this API cannot be deleted in the Feishu
// admin console. Call this at most once (persist the result in platform_settings).
func (c *Client) CreateApprovalDefinition(ctx context.Context, def ApprovalDefinition) (string, error) {
	i18nKey := "@i18n@approval_name"

	// Build node list with START and END sentinels.
	nodes := []map[string]any{
		{"id": "start", "type": "AND", "name": "@i18n@node_start"},
	}
	for _, n := range def.Nodes {
		nodes = append(nodes, map[string]any{
			"id":   n.ID,
			"type": n.Type,
			"name": "@i18n@node_" + n.ID,
			"approver": []map[string]string{
				{"type": n.ApproverType},
			},
		})
	}
	nodes = append(nodes, map[string]any{
		"id": "end", "type": "AND", "name": "@i18n@node_end",
	})

	payload := map[string]any{
		"approval_name": i18nKey,
		"form": map[string]any{
			"form_content": def.FormJSON,
		},
		"node_list": nodes,
		"viewers": []map[string]string{
			{"viewer_type": "TENANT"},
		},
		"i18n_resources": []map[string]any{
			{
				"locale":    "zh-CN",
				"is_default": true,
				"texts": []map[string]string{
					{"key": "@i18n@approval_name", "value": def.Name},
					{"key": "@i18n@node_start", "value": "开始"},
					{"key": "@i18n@node_end", "value": "结束"},
					{"key": "@i18n@node_approve_node", "value": "审批"},
				},
			},
			{
				"locale":     "en-US",
				"is_default": false,
				"texts": []map[string]string{
					{"key": "@i18n@approval_name", "value": def.Name},
					{"key": "@i18n@node_start", "value": "Start"},
					{"key": "@i18n@node_end", "value": "End"},
					{"key": "@i18n@node_approve_node", "value": "Review"},
				},
			},
		},
	}

	var resp approvalCreateResponse
	if err := c.doJSON(ctx, http.MethodPost, baseURL+"/approval/v4/approvals", payload, &resp); err != nil {
		return "", err
	}
	if resp.Code != 0 {
		return "", fmt.Errorf("feishu create approval definition: code=%d msg=%s", resp.Code, resp.Msg)
	}
	return resp.Data.ApprovalCode, nil
}

// ---------------------------------------------------------------------------
// Approval instance (per publish)
// ---------------------------------------------------------------------------

// CreateInstanceRequest contains the fields needed to submit an approval.
type CreateInstanceRequest struct {
	ApprovalCode string
	FormJSON     string // JSON array of field values
	OpenID       string // initiator's Feishu open_id
}

type instanceCreateResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		InstanceCode string `json:"instance_code"`
	} `json:"data"`
}

// CreateInstance submits a new approval instance in Feishu. Returns the
// instance_code which is used to correlate webhook callbacks.
func (c *Client) CreateInstance(ctx context.Context, req CreateInstanceRequest) (string, error) {
	payload := map[string]any{
		"approval_code": req.ApprovalCode,
		"form":          req.FormJSON,
		"open_id":       req.OpenID,
	}

	var resp instanceCreateResponse
	if err := c.doJSON(ctx, http.MethodPost, baseURL+"/approval/v4/instances", payload, &resp); err != nil {
		return "", err
	}
	if resp.Code != 0 {
		return "", fmt.Errorf("feishu create instance: code=%d msg=%s", resp.Code, resp.Msg)
	}
	return resp.Data.InstanceCode, nil
}

// ---------------------------------------------------------------------------
// Get instance (polling fallback)
// ---------------------------------------------------------------------------

// InstanceStatus is the parsed response from the get-instance API.
type InstanceStatus struct {
	Status       string // PENDING, APPROVED, REJECTED, CANCELED, DELETED
	ApprovalCode string
}

type instanceGetResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Status       string `json:"status"`
		ApprovalCode string `json:"approval_code"`
	} `json:"data"`
}

// GetInstance retrieves the current status of an approval instance.
func (c *Client) GetInstance(ctx context.Context, instanceCode string) (*InstanceStatus, error) {
	url := baseURL + "/approval/v4/instances/" + instanceCode
	var resp instanceGetResponse
	if err := c.doJSON(ctx, http.MethodGet, url, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("feishu get instance: code=%d msg=%s", resp.Code, resp.Msg)
	}
	return &InstanceStatus{
		Status:       resp.Data.Status,
		ApprovalCode: resp.Data.ApprovalCode,
	}, nil
}

// ---------------------------------------------------------------------------
// Get approval definition (for widget-id discovery)
// ---------------------------------------------------------------------------

// ApprovalWidget is one form control in an approval template. Feishu
// auto-generates `widget1778...` style IDs that we can't change in the
// admin UI, so at startup portal-api fetches the live template and
// resolves field IDs by matching on Name (the Chinese title the operator
// typed in).
type ApprovalWidget struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"` // human-readable title, e.g. "命名空间"
	Type     string                 `json:"type"` // input, textarea, radioV2, ...
	Required bool                   `json:"required"`
	Options  []ApprovalWidgetOption `json:"option,omitempty"`
}

// ApprovalWidgetOption is one row of a radioV2 / checkbox-style control.
// The submitted form carries `Value` (the option key, like
// "mp2as26r-22tnphn7koq-0"); humans only ever see `Text` (e.g. "MCP").
type ApprovalWidgetOption struct {
	Value string `json:"value"`
	Text  string `json:"text"`
}

type approvalGetResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		ApprovalName string `json:"approval_name"`
		Status       string `json:"status"`
		// Feishu returns `form` as a JSON-encoded *string*, not a nested
		// array — we decode it in a second pass below.
		Form string `json:"form"`
	} `json:"data"`
}

// GetApprovalDefinition fetches the live template, decodes the embedded
// form JSON, and returns the widget list as typed structs. Used at
// startup to resolve widget IDs by their Chinese display name so we
// don't have to hard-code Feishu's auto-generated IDs in env vars.
func (c *Client) GetApprovalDefinition(ctx context.Context, approvalCode string) ([]ApprovalWidget, error) {
	url := baseURL + "/approval/v4/approvals/" + approvalCode + "?locale=zh-CN"
	var resp approvalGetResponse
	if err := c.doJSON(ctx, http.MethodGet, url, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("feishu get approval: code=%d msg=%s", resp.Code, resp.Msg)
	}
	var widgets []ApprovalWidget
	if err := json.Unmarshal([]byte(resp.Data.Form), &widgets); err != nil {
		return nil, fmt.Errorf("decode approval form: %w", err)
	}
	return widgets, nil
}

// ---------------------------------------------------------------------------
// User lookup
// ---------------------------------------------------------------------------

type batchGetIDResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		UserList []struct {
			UserID string `json:"user_id"`
			Email  string `json:"email"`
		} `json:"user_list"`
	} `json:"data"`
}

// LookupUserByEmail resolves an email address to a Feishu open_id (user_id).
// Returns an error if the user is not found.
func (c *Client) LookupUserByEmail(ctx context.Context, email string) (string, error) {
	payload := map[string]any{
		"emails": []string{email},
	}
	var resp batchGetIDResponse
	if err := c.doJSON(ctx, http.MethodPost, baseURL+"/contact/v3/users/batch_get_id", payload, &resp); err != nil {
		return "", err
	}
	if resp.Code != 0 {
		return "", fmt.Errorf("feishu lookup user: code=%d msg=%s", resp.Code, resp.Msg)
	}
	if len(resp.Data.UserList) == 0 || resp.Data.UserList[0].UserID == "" {
		return "", fmt.Errorf("feishu user not found for email %q", email)
	}
	return resp.Data.UserList[0].UserID, nil
}

// ---------------------------------------------------------------------------
// Shared HTTP helper
// ---------------------------------------------------------------------------

// doJSON sends an authenticated JSON request to the Feishu API. If body is
// nil, no request body is sent (GET). The response is decoded into result.
func (c *Client) doJSON(ctx context.Context, method, url string, body, result any) error {
	token, err := c.ensureToken(ctx)
	if err != nil {
		return err
	}

	var bodyReader io.Reader
	if body != nil {
		b, marshalErr := json.Marshal(body)
		if marshalErr != nil {
			return fmt.Errorf("marshal request: %w", marshalErr)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("feishu api %s %s: %w", method, url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("feishu api %s %s: status %d body=%s", method, url, resp.StatusCode, string(respBody))
	}

	if result != nil {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return fmt.Errorf("feishu api decode: %w", err)
		}
	}
	return nil
}
