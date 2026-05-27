// mcp-registry binary entry point.
//
// Implements the read paths of MCP Registry v0.1 plus a single OIDC-gated
// write path (POST /v0/publish). Reads from the same Postgres schema as
// portal-api — every published version with kind='mcp' surfaces here as a
// v0.1 server entry.
package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"github.com/org/ai-tools-hub/packages/go-common/logging"
	"github.com/org/ai-tools-hub/packages/go-common/version"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Printf("mcp-registry %s (%s) %s\n", version.Version, version.Commit, version.BuildDate)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mcp-registry:", err)
		os.Exit(1)
	}
}

func run() error {
	logger := logging.New(getEnv("LOG_LEVEL", "info"), nil)
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open pool: %w", err)
	}
	defer pool.Close()

	secret := []byte(os.Getenv("SESSION_SECRET"))
	if len(secret) < 16 {
		return errors.New("SESSION_SECRET must be at least 16 chars and match portal-api")
	}

	corsAllow := strings.Split(getEnv("CORS_ALLOW_ORIGINS", "*"), ",")

	srv := &server{db: pool, secret: secret, logger: logger}

	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Use(middleware.Recover())
	e.Use(middleware.RequestID())
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: corsAllow,
		AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodOptions},
		AllowHeaders: []string{echo.HeaderContentType, echo.HeaderAuthorization},
	}))

	e.GET("/healthz", srv.healthz)
	e.GET("/.well-known/mcp-registry", srv.wellKnown)
	e.GET("/v0/servers", srv.listServers)
	e.GET("/v0/servers/:namespace/:name", srv.getServer)
	e.GET("/v0/servers/:namespace/:name/versions", srv.listServerVersions)
	e.POST("/v0/publish", srv.publish, srv.requireAuth)

	addr := ":" + getEnv("PORT", "8080")
	httpSrv := &http.Server{Addr: addr, Handler: e, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	logger.Info("mcp-registry listening", "addr", addr, "cors", corsAllow)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// --- server ----------------------------------------------------------------

type server struct {
	db     *pgxpool.Pool
	secret []byte
	logger interface {
		Info(msg string, args ...any)
	}
}

func (s *server) healthz(c echo.Context) error {
	if err := s.db.Ping(c.Request().Context()); err != nil {
		return c.JSON(http.StatusServiceUnavailable, echo.Map{"status": "down", "error": err.Error()})
	}
	return c.JSON(http.StatusOK, echo.Map{"status": "ok"})
}

func (s *server) wellKnown(c echo.Context) error {
	return c.JSON(http.StatusOK, echo.Map{
		"version": "0.1",
		"endpoints": []string{
			"/v0/servers",
			"/v0/servers/{namespace}/{name}",
			"/v0/servers/{namespace}/{name}/versions",
			"/v0/publish",
		},
		"oauth": echo.Map{
			"device_code_url": "/api/v1/auth/device/code",
			"token_url":       "/api/v1/auth/device/token",
		},
	})
}

// MCP v0.1 server entry — wire shape compatible with what Cursor/Codex expect.
type serverEntry struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"` // "{namespace}/{name}"
	Description string         `json:"description"`
	Version     string         `json:"version"`
	Manifest    map[string]any `json:"manifest"` // mcp.json shape
	UpdatedAt   time.Time      `json:"updated_at"`
}

func (s *server) listServers(c echo.Context) error {
	q := c.QueryParam("q")
	limit := 50
	const sql = `
		SELECT p.id, p.namespace, p.name, p.description,
		       v.semver, v.manifest, p.updated_at
		FROM packages p
		JOIN LATERAL (
		  SELECT semver, manifest FROM versions
		  WHERE package_id = p.id AND status = 'published'
		  ORDER BY published_at DESC LIMIT 1
		) v ON true
		WHERE p.kind = 'mcp'
		  AND ($1 = '' OR p.display_name ILIKE '%' || $1 || '%' OR p.description ILIKE '%' || $1 || '%')
		ORDER BY p.updated_at DESC
		LIMIT $2`
	rows, err := s.db.Query(c.Request().Context(), sql, q, limit)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
	}
	defer rows.Close()
	servers := []serverEntry{}
	for rows.Next() {
		var (
			id, ns, name, desc, semver string
			manifest                   []byte
			updatedAt                  time.Time
		)
		if err := rows.Scan(&id, &ns, &name, &desc, &semver, &manifest, &updatedAt); err != nil {
			return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
		}
		var m map[string]any
		_ = json.Unmarshal(manifest, &m)
		servers = append(servers, serverEntry{
			ID: id, Name: ns + "/" + name, Description: desc,
			Version: semver, Manifest: m, UpdatedAt: updatedAt,
		})
	}
	return c.JSON(http.StatusOK, echo.Map{"servers": servers, "total": len(servers)})
}

func (s *server) getServer(c echo.Context) error {
	ns := c.Param("namespace")
	name := c.Param("name")
	const sql = `
		SELECT p.id, p.description, v.semver, v.manifest, p.updated_at
		FROM packages p
		JOIN LATERAL (
		  SELECT semver, manifest FROM versions
		  WHERE package_id = p.id AND status = 'published'
		  ORDER BY published_at DESC LIMIT 1
		) v ON true
		WHERE p.kind = 'mcp' AND p.namespace = $1 AND p.name = $2`
	var (
		id, desc, semver string
		manifest         []byte
		updatedAt        time.Time
	)
	if err := s.db.QueryRow(c.Request().Context(), sql, ns, name).
		Scan(&id, &desc, &semver, &manifest, &updatedAt); err != nil {
		return c.JSON(http.StatusNotFound, echo.Map{"error": "not found"})
	}
	var m map[string]any
	_ = json.Unmarshal(manifest, &m)
	return c.JSON(http.StatusOK, serverEntry{
		ID: id, Name: ns + "/" + name, Description: desc,
		Version: semver, Manifest: m, UpdatedAt: updatedAt,
	})
}

// versionEntry mirrors a row in the `versions` table, projected onto the
// MCP Registry v0.1 wire shape. We surface every published row, newest first.
type versionEntry struct {
	Semver      string         `json:"version"`
	Manifest    map[string]any `json:"manifest"`
	ArtifactURI string         `json:"artifact_uri,omitempty"`
	ArtifactSHA string         `json:"artifact_sha,omitempty"`
	Status      string         `json:"status"`
	PublishedAt *time.Time     `json:"published_at,omitempty"`
}

// listServerVersions returns the full version history for a single server.
// Spec ref: GET /v0/servers/{namespace}/{name}/versions on
// modelcontextprotocol/registry. Yanked versions are included so SBOM /
// audit consumers can reconstruct the timeline; clients that only want
// installable versions should filter on status == "published".
func (s *server) listServerVersions(c echo.Context) error {
	ns := c.Param("namespace")
	name := c.Param("name")
	const sql = `
		SELECT v.semver, v.manifest, v.artifact_uri, v.artifact_sha,
		       v.status, v.published_at
		FROM versions v
		JOIN packages p ON p.id = v.package_id
		WHERE p.kind = 'mcp' AND p.namespace = $1 AND p.name = $2
		ORDER BY v.published_at DESC NULLS LAST, v.created_at DESC`
	rows, err := s.db.Query(c.Request().Context(), sql, ns, name)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
	}
	defer rows.Close()
	out := []versionEntry{}
	for rows.Next() {
		var (
			semver, status, artifactURI, artifactSHA string
			manifest                                 []byte
			publishedAt                              *time.Time
		)
		if err := rows.Scan(&semver, &manifest, &artifactURI, &artifactSHA,
			&status, &publishedAt); err != nil {
			return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
		}
		var m map[string]any
		_ = json.Unmarshal(manifest, &m)
		out = append(out, versionEntry{
			Semver: semver, Manifest: m,
			ArtifactURI: artifactURI, ArtifactSHA: artifactSHA,
			Status: status, PublishedAt: publishedAt,
		})
	}
	if rows.Err() != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"error": rows.Err().Error()})
	}
	if len(out) == 0 {
		// Distinguish "no such server" from "server with no versions" by
		// checking the package row.
		var exists bool
		_ = s.db.QueryRow(c.Request().Context(),
			`SELECT EXISTS(SELECT 1 FROM packages WHERE kind='mcp' AND namespace=$1 AND name=$2)`,
			ns, name).Scan(&exists)
		if !exists {
			return c.JSON(http.StatusNotFound, echo.Map{"error": "server not found"})
		}
	}
	return c.JSON(http.StatusOK, echo.Map{
		"name":     ns + "/" + name,
		"versions": out,
		"total":    len(out),
	})
}

// --- publish (forwards to portal-api in M2; for M1 we just enforce auth) ---

func (s *server) publish(c echo.Context) error {
	// In M1 the canonical publish path is portal-api. mcp-registry doesn't
	// accept direct writes — it's a read-mostly registry surface. We expose
	// 405 with a hint pointing publishers at portal-api.
	return c.JSON(http.StatusMethodNotAllowed, echo.Map{
		"error":  "direct publish disabled; use portal-api",
		"hint":   "POST /api/v1/packages/{kind}/{ns}/{name}/versions on portal-api",
		"reason": "single source of truth in M1; mcp-registry is read-only.",
	})
}

// --- auth middleware --------------------------------------------------------

func (s *server) requireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		hdr := c.Request().Header.Get("Authorization")
		tok, ok := strings.CutPrefix(hdr, "Bearer ")
		if !ok || tok == "" {
			return c.JSON(http.StatusUnauthorized, echo.Map{"error": "missing bearer token"})
		}
		if err := s.verifyHS256(tok); err != nil {
			return c.JSON(http.StatusUnauthorized, echo.Map{"error": err.Error()})
		}
		return next(c)
	}
}

func (s *server) verifyHS256(tok string) error {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return errors.New("malformed jwt")
	}
	signing := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signing))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return errors.New("bad signature")
	}
	cb, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("decode claims: %w", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(cb, &claims); err != nil {
		return err
	}
	if expFloat, ok := claims["exp"].(float64); ok {
		if int64(expFloat) < time.Now().Unix() {
			return errors.New("token expired")
		}
	}
	return nil
}

func getEnv(k, d string) string {
	if v, ok := os.LookupEnv(k); ok {
		return v
	}
	return d
}
