// portal-api binary entry point.
//
// Configuration is read from environment variables. Required:
//
//	DATABASE_URL                postgres connection string
//	MINIO_ENDPOINT              host:port (internal — what portal-api dials)
//	MINIO_ACCESS_KEY            access key id
//	MINIO_SECRET_KEY            secret key
//	SESSION_SECRET              random 32+ char secret for HS256 JWT signing
//
// Optional:
//
//	AUTH_MODE              dev|oidc|feishu           default: dev
//	MINIO_BUCKET           bucket name               default: ai-tools-hub
//	MINIO_PUBLIC_ENDPOINT  host:port that the *consumer* of presigned URLs
//	                       reaches MinIO at. Defaults to MINIO_ENDPOINT;
//	                       override (e.g. "localhost:9000") when portal-api
//	                       runs in docker but the CLI runs on the host.
//	PORT                   listen port               default: 8080
//	LOG_LEVEL              debug|info|warn|error     default: info
//	FEISHU_APP_ID          enables Feishu integration (approvals + OAuth)
//	FEISHU_APP_SECRET      paired with FEISHU_APP_ID
//	FEISHU_REDIRECT_URI    OAuth callback URI registered on open.feishu.cn,
//	                       e.g. http://localhost:3000/api/portal/auth/feishu/callback
//	PORTAL_WEB_URL         portal-web origin to bounce to after OAuth
//	                       completes, e.g. http://localhost:3000
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/org/ai-tools-hub/packages/go-common/logging"
	"github.com/org/ai-tools-hub/packages/go-common/objstore"
	"github.com/org/ai-tools-hub/packages/go-common/version"

	"github.com/org/ai-tools-hub/services/portal-api/internal/api"
	"github.com/org/ai-tools-hub/services/portal-api/internal/auth"
	"github.com/org/ai-tools-hub/services/portal-api/internal/feishu"
	"github.com/org/ai-tools-hub/services/portal-api/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Printf("portal-api %s (%s) %s\n", version.Version, version.Commit, version.BuildDate)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "portal-api:", err)
		os.Exit(1)
	}
}

func run() error {
	logger := logging.New(getEnv("LOG_LEVEL", "info"), nil)
	logger.Info("starting", "version", version.Version, "commit", version.Commit)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	st, err := store.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer st.Close()

	// M1: apply embedded migrations on every start. Schema is idempotent
	// (CREATE … IF NOT EXISTS), so this is safe across restarts.
	if migErr := st.Migrate(ctx); migErr != nil {
		return fmt.Errorf("migrate: %w", migErr)
	}
	if strings.EqualFold(getEnv("SEED_ON_START", ""), "true") {
		if seedErr := st.Seed(ctx); seedErr != nil {
			return fmt.Errorf("seed: %w", seedErr)
		}
		logger.Info("applied seed data")
	}
	logger.Info("migrations applied")

	objCfg := objstore.Config{
		Endpoint:       os.Getenv("MINIO_ENDPOINT"),
		PublicEndpoint: os.Getenv("MINIO_PUBLIC_ENDPOINT"),
		AccessKey:      os.Getenv("MINIO_ACCESS_KEY"),
		SecretKey:      os.Getenv("MINIO_SECRET_KEY"),
		Bucket:         getEnv("MINIO_BUCKET", "ai-tools-hub"),
		UseSSL:         strings.EqualFold(os.Getenv("MINIO_USE_SSL"), "true"),
		Region:         getEnv("MINIO_REGION", "us-east-1"),
	}
	if objCfg.Endpoint == "" || objCfg.AccessKey == "" || objCfg.SecretKey == "" {
		return errors.New("MINIO_ENDPOINT / MINIO_ACCESS_KEY / MINIO_SECRET_KEY are required")
	}
	obj, err := objstore.New(ctx, objCfg)
	if err != nil {
		return fmt.Errorf("objstore: %w", err)
	}

	// Feishu client (optional). Used for both approval workflow and OAuth
	// login. We build it before auth so we can hand the OAuth surface to
	// auth.Service in a single Config.
	var feishuClient *feishu.Client
	if appID := os.Getenv("FEISHU_APP_ID"); appID != "" {
		feishuClient = feishu.New(feishu.Config{
			AppID:             appID,
			AppSecret:         os.Getenv("FEISHU_APP_SECRET"),
			VerificationToken: os.Getenv("FEISHU_VERIFICATION_TOKEN"),
		})
	}

	portalWebURL := getEnv("PORTAL_WEB_URL", "http://localhost:3000")
	approvalEnabled := strings.EqualFold(os.Getenv("FEISHU_APPROVAL_ENABLED"), "true")

	mode := auth.Mode(getEnv("AUTH_MODE", "dev"))
	secret := []byte(getEnv("SESSION_SECRET", ""))
	if len(secret) < 16 {
		return errors.New("SESSION_SECRET must be at least 16 chars")
	}
	authCfg := auth.Config{
		Mode:          mode,
		IssuerURL:     os.Getenv("OIDC_ISSUER_URL"),
		ClientID:      os.Getenv("OIDC_CLIENT_ID"),
		ClientSecret:  os.Getenv("OIDC_CLIENT_SECRET"),
		SessionSecret: secret,
		SessionTTL:    time.Hour,
		PortalWebURL:  portalWebURL,
	}
	if feishuClient != nil {
		authCfg.FeishuRedirectURI = os.Getenv("FEISHU_REDIRECT_URI")
		authCfg.FeishuOAuthClient = feishuOAuthAdapter{c: feishuClient}
	}
	authSvc, err := auth.New(authCfg, st)
	if err != nil {
		return fmt.Errorf("auth init: %w", err)
	}

	if feishuClient != nil {
		if authCfg.FeishuRedirectURI != "" {
			logger.Info("feishu oauth enabled", "redirect_uri", authCfg.FeishuRedirectURI)
		}
	}

	var feishuFieldMap *feishu.FieldMap
	if feishuClient != nil && approvalEnabled {
		approvalCode, err := ensureApprovalDefinition(ctx, st, feishuClient)
		if err != nil {
			return fmt.Errorf("feishu approval setup: %w", err)
		}
		// Resolve the template's widget IDs by their Chinese titles so
		// buildApprovalForm sends form values keyed to the real widgets.
		// We do this even when the operator hand-built the template,
		// because Feishu auto-generates widget IDs we can't influence.
		feishuFieldMap, err = feishuClient.ResolveFieldMapFromAPI(ctx, approvalCode)
		if err != nil {
			return fmt.Errorf("resolve feishu approval template: %w", err)
		}
		logger.Info("feishu approval enabled",
			"approval_code", approvalCode,
			"kind_widget", feishuFieldMap.KindWidgetID,
			"version_widget", feishuFieldMap.VersionWidgetID,
		)
	}

	server := api.NewServer(api.Config{
		Store:           st,
		Auth:            authSvc,
		Obj:             obj,
		Feishu:          feishuClient,
		FeishuFieldMap:  feishuFieldMap,
		ApprovalEnabled: approvalEnabled,
		PortalWebURL:    portalWebURL,
	})

	addr := ":" + getEnv("PORT", "8080")
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	logger.Info("listening", "addr", addr, "auth_mode", mode)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func getEnv(k, d string) string {
	if v, ok := os.LookupEnv(k); ok {
		return v
	}
	return d
}

// feishuOAuthAdapter adapts *feishu.Client to the narrow auth.FeishuOAuth
// interface. Kept here (not in either package) to avoid a circular import
// between `auth` and `feishu`.
type feishuOAuthAdapter struct{ c *feishu.Client }

func (a feishuOAuthAdapter) AuthorizeURL(redirectURI, state string) string {
	return a.c.AuthorizeURL(redirectURI, state)
}

func (a feishuOAuthAdapter) ExchangeCodeForUser(ctx context.Context, code, redirectURI string) (*auth.FeishuUser, error) {
	info, err := a.c.ExchangeCodeForUser(ctx, code, redirectURI)
	if err != nil {
		return nil, err
	}
	return toAuthUser(info), nil
}

func (a feishuOAuthAdapter) RefreshUserToken(ctx context.Context, refreshToken string) (*auth.FeishuUser, error) {
	info, err := a.c.RefreshUserToken(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	return toAuthUser(info), nil
}

func toAuthUser(info *feishu.OAuthUserInfo) *auth.FeishuUser {
	return &auth.FeishuUser{
		OpenID:           info.OpenID,
		UnionID:          info.UnionID,
		UserID:           info.UserID,
		Email:            info.Email,
		Name:             info.Name,
		AvatarURL:        info.AvatarURL,
		AccessToken:      info.AccessToken,
		RefreshToken:     info.RefreshToken,
		ExpiresIn:        info.ExpiresIn,
		RefreshExpiresIn: info.RefreshExpiresIn,
	}
}

// ensureApprovalDefinition resolves the Feishu approval template code, in
// this priority order:
//
//  1. FEISHU_APPROVAL_CODE env var — for tenants where the template was
//     created manually in the Feishu admin UI. The code is persisted to
//     platform_settings so the env var only needs to be set once.
//  2. platform_settings.feishu_approval_code — previously bootstrapped.
//  3. Call Feishu CreateApprovalDefinition to register a new template,
//     then persist the returned code. Use this only when you actually
//     want portal-api to own the template lifecycle.
//
// IMPORTANT: path (3) creates a Feishu approval definition that can NOT be
// deleted from the admin console afterwards. Prefer (1) for production.
func ensureApprovalDefinition(ctx context.Context, st *store.Store, fc *feishu.Client) (string, error) {
	const settingKey = "feishu_approval_code"

	// (1) env override — highest priority. Persist on first use.
	if envCode := strings.TrimSpace(os.Getenv("FEISHU_APPROVAL_CODE")); envCode != "" {
		stored, err := st.GetPlatformSetting(ctx, settingKey)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
		if stored != envCode {
			if err := st.SetPlatformSetting(ctx, settingKey, envCode); err != nil {
				return "", fmt.Errorf("persist approval code from env: %w", err)
			}
		}
		return envCode, nil
	}

	// (2) already bootstrapped.
	code, err := st.GetPlatformSetting(ctx, settingKey)
	if err == nil && code != "" {
		return code, nil
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", err
	}

	// (3) first run — create the approval definition.
	formJSON := `[
		{"id":"kind","type":"input","name":"Package Kind"},
		{"id":"namespace","type":"input","name":"Namespace"},
		{"id":"name","type":"input","name":"Name"},
		{"id":"version","type":"input","name":"Version"},
		{"id":"publisher","type":"input","name":"Publisher"},
		{"id":"description","type":"textarea","name":"Description"}
	]`
	code, err = fc.CreateApprovalDefinition(ctx, feishu.ApprovalDefinition{
		Name:     "AI Tools Hub - Package Publish Approval",
		FormJSON: formJSON,
		Nodes: []feishu.ApprovalNode{{
			ID:           "approve_node",
			Name:         "Publish Reviewer",
			Type:         "AND",
			ApproverType: "Free",
		}},
	})
	if err != nil {
		return "", fmt.Errorf("create definition: %w", err)
	}

	if err := st.SetPlatformSetting(ctx, settingKey, code); err != nil {
		return "", fmt.Errorf("persist approval code: %w", err)
	}
	return code, nil
}
