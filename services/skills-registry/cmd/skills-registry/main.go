// skills-registry binary entry point.
//
// A read-only registry surface for Agent Skills, modeled on the
// agentskills.io v1 contract. It shares the same Postgres schema as
// portal-api — every published version with kind='skill' surfaces here.
//
// Like mcp-registry, this service does NOT accept direct writes in M1.
// Publishing happens through portal-api (single source of truth); the
// POST /skills/v1/skills/.../versions endpoint returns 405 with a hint.
//
// The archive endpoint mints presigned MinIO GET URLs from the same bucket
// portal-api uses; we share packages/go-common/objstore to keep that logic
// in lock-step.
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
	"github.com/org/ai-tools-hub/packages/go-common/objstore"
	"github.com/org/ai-tools-hub/packages/go-common/version"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Printf("skills-registry %s (%s) %s\n", version.Version, version.Commit, version.BuildDate)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "skills-registry:", err)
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

	obj, err := objstore.New(ctx, objstore.Config{
		Endpoint:       os.Getenv("MINIO_ENDPOINT"),
		PublicEndpoint: os.Getenv("MINIO_PUBLIC_ENDPOINT"),
		AccessKey:      os.Getenv("MINIO_ACCESS_KEY"),
		SecretKey:      os.Getenv("MINIO_SECRET_KEY"),
		UseSSL:         os.Getenv("MINIO_USE_SSL") == "true",
		Bucket:         getEnv("MINIO_BUCKET", "ai-tools-hub"),
		Region:         getEnv("MINIO_REGION", "us-east-1"),
	})
	if err != nil {
		return fmt.Errorf("init objstore: %w", err)
	}

	corsAllow := strings.Split(getEnv("CORS_ALLOW_ORIGINS", "*"), ",")

	srv := &server{db: pool, secret: secret, obj: obj, logger: logger}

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
	e.GET("/.well-known/skills-registry", srv.wellKnown)
	e.GET("/skills/v1/skills", srv.listSkills)
	e.GET("/skills/v1/skills/:namespace/:name", srv.getSkill)
	e.GET("/skills/v1/skills/:namespace/:name/versions", srv.listSkillVersions)
	e.GET("/skills/v1/skills/:namespace/:name/:version/manifest", srv.getManifest)
	e.GET("/skills/v1/skills/:namespace/:name/:version/archive", srv.getArchive)
	e.POST("/skills/v1/skills/:namespace/:name/versions", srv.publish, srv.requireAuth)

	addr := ":" + getEnv("PORT", "8080")
	httpSrv := &http.Server{Addr: addr, Handler: e, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	logger.Info("skills-registry listening", "addr", addr, "cors", corsAllow, "bucket", obj.Bucket())
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// --- server ----------------------------------------------------------------

type server struct {
	db     *pgxpool.Pool
	secret []byte
	obj    *objstore.Client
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
		"version":  "1",
		"contract": "agentskills.io/v1",
		"endpoints": []string{
			"/skills/v1/skills",
			"/skills/v1/skills/{namespace}/{name}",
			"/skills/v1/skills/{namespace}/{name}/versions",
			"/skills/v1/skills/{namespace}/{name}/{version}/manifest",
			"/skills/v1/skills/{namespace}/{name}/{version}/archive",
		},
		"oauth": echo.Map{
			"device_code_url": "/api/v1/auth/device/code",
			"token_url":       "/api/v1/auth/device/token",
		},
	})
}

// skillEntry is the wire shape for list/detail responses. We surface the
// "latest published" version as the default and let consumers fetch the
// full version history via /versions.
type skillEntry struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"` // "{namespace}/{name}"
	Description string         `json:"description"`
	Tags        []string       `json:"tags"`
	OwnerTeam   string         `json:"owner_team"`
	Visibility  string         `json:"visibility"`
	Version     string         `json:"version"`
	Manifest    map[string]any `json:"manifest"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

func (s *server) listSkills(c echo.Context) error {
	q := c.QueryParam("q")
	limit := 50
	const sql = `
		SELECT p.id, p.namespace, p.name, p.description, p.tags,
		       p.owner_team, p.visibility,
		       v.semver, v.manifest, p.updated_at
		FROM packages p
		JOIN LATERAL (
		  SELECT semver, manifest FROM versions
		  WHERE package_id = p.id AND status = 'published'
		  ORDER BY published_at DESC LIMIT 1
		) v ON true
		WHERE p.kind = 'skill'
		  AND ($1 = '' OR p.display_name ILIKE '%' || $1 || '%' OR p.description ILIKE '%' || $1 || '%')
		ORDER BY p.updated_at DESC
		LIMIT $2`
	rows, err := s.db.Query(c.Request().Context(), sql, q, limit)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
	}
	defer rows.Close()
	out := []skillEntry{}
	for rows.Next() {
		var (
			id, ns, name, desc, owner, vis, semver string
			tags                                   []string
			manifest                               []byte
			updatedAt                              time.Time
		)
		if err := rows.Scan(&id, &ns, &name, &desc, &tags, &owner, &vis, &semver, &manifest, &updatedAt); err != nil {
			return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
		}
		var m map[string]any
		_ = json.Unmarshal(manifest, &m)
		out = append(out, skillEntry{
			ID: id, Name: ns + "/" + name, Description: desc,
			Tags: tags, OwnerTeam: owner, Visibility: vis,
			Version: semver, Manifest: m, UpdatedAt: updatedAt,
		})
	}
	return c.JSON(http.StatusOK, echo.Map{"skills": out, "total": len(out)})
}

func (s *server) getSkill(c echo.Context) error {
	ns := c.Param("namespace")
	name := c.Param("name")
	const sql = `
		SELECT p.id, p.description, p.tags, p.owner_team, p.visibility,
		       v.semver, v.manifest, p.updated_at
		FROM packages p
		JOIN LATERAL (
		  SELECT semver, manifest FROM versions
		  WHERE package_id = p.id AND status = 'published'
		  ORDER BY published_at DESC LIMIT 1
		) v ON true
		WHERE p.kind = 'skill' AND p.namespace = $1 AND p.name = $2`
	var (
		id, desc, owner, vis, semver string
		tags                         []string
		manifest                     []byte
		updatedAt                    time.Time
	)
	if err := s.db.QueryRow(c.Request().Context(), sql, ns, name).
		Scan(&id, &desc, &tags, &owner, &vis, &semver, &manifest, &updatedAt); err != nil {
		return c.JSON(http.StatusNotFound, echo.Map{"error": "not found"})
	}
	var m map[string]any
	_ = json.Unmarshal(manifest, &m)
	return c.JSON(http.StatusOK, skillEntry{
		ID: id, Name: ns + "/" + name, Description: desc,
		Tags: tags, OwnerTeam: owner, Visibility: vis,
		Version: semver, Manifest: m, UpdatedAt: updatedAt,
	})
}

// versionEntry mirrors a row in the `versions` table. Yanked versions are
// included so audit / SBOM consumers can rebuild the full timeline; clients
// that only want installable rows should filter on status == "published".
type versionEntry struct {
	Semver      string         `json:"version"`
	Manifest    map[string]any `json:"manifest"`
	ArtifactURI string         `json:"artifact_uri,omitempty"`
	ArtifactSHA string         `json:"artifact_sha,omitempty"`
	Status      string         `json:"status"`
	PublishedAt *time.Time     `json:"published_at,omitempty"`
}

func (s *server) listSkillVersions(c echo.Context) error {
	ns := c.Param("namespace")
	name := c.Param("name")
	const sql = `
		SELECT v.semver, v.manifest, v.artifact_uri, v.artifact_sha,
		       v.status, v.published_at
		FROM versions v
		JOIN packages p ON p.id = v.package_id
		WHERE p.kind = 'skill' AND p.namespace = $1 AND p.name = $2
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
		if err := rows.Scan(&semver, &manifest, &artifactURI, &artifactSHA, &status, &publishedAt); err != nil {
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
		var exists bool
		_ = s.db.QueryRow(c.Request().Context(),
			`SELECT EXISTS(SELECT 1 FROM packages WHERE kind='skill' AND namespace=$1 AND name=$2)`,
			ns, name).Scan(&exists)
		if !exists {
			return c.JSON(http.StatusNotFound, echo.Map{"error": "skill not found"})
		}
	}
	return c.JSON(http.StatusOK, echo.Map{
		"name":     ns + "/" + name,
		"versions": out,
		"total":    len(out),
	})
}

func (s *server) getManifest(c echo.Context) error {
	ns := c.Param("namespace")
	name := c.Param("name")
	ver := c.Param("version")
	const sql = `
		SELECT v.manifest, v.status
		FROM versions v
		JOIN packages p ON p.id = v.package_id
		WHERE p.kind = 'skill' AND p.namespace = $1 AND p.name = $2 AND v.semver = $3`
	var (
		manifest []byte
		status   string
	)
	if err := s.db.QueryRow(c.Request().Context(), sql, ns, name, ver).
		Scan(&manifest, &status); err != nil {
		return c.JSON(http.StatusNotFound, echo.Map{"error": "version not found"})
	}
	var m map[string]any
	_ = json.Unmarshal(manifest, &m)
	return c.JSON(http.StatusOK, echo.Map{
		"name":     ns + "/" + name,
		"version":  ver,
		"status":   status,
		"manifest": m,
	})
}

// getArchive 302-redirects to a presigned MinIO GET URL for the version's
// tarball. Following the agentskills.io v1 archive contract: clients hit a
// stable URL, the registry mints a short-lived signed URL, the CDN/object
// store serves the bytes. This keeps the registry on the control plane.
func (s *server) getArchive(c echo.Context) error {
	ns := c.Param("namespace")
	name := c.Param("name")
	ver := c.Param("version")
	const sql = `
		SELECT v.artifact_uri, v.artifact_sha, v.status
		FROM versions v
		JOIN packages p ON p.id = v.package_id
		WHERE p.kind = 'skill' AND p.namespace = $1 AND p.name = $2 AND v.semver = $3`
	var (
		uri, sha, status string
	)
	if err := s.db.QueryRow(c.Request().Context(), sql, ns, name, ver).
		Scan(&uri, &sha, &status); err != nil {
		return c.JSON(http.StatusNotFound, echo.Map{"error": "version not found"})
	}
	if status != "published" {
		return c.JSON(http.StatusGone, echo.Map{"error": "version is not published", "status": status})
	}
	bucket, key, err := parseS3URI(uri)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
	}
	if bucket != s.obj.Bucket() {
		return c.JSON(http.StatusInternalServerError,
			echo.Map{"error": "artifact not in this registry's bucket", "want": s.obj.Bucket(), "have": bucket})
	}
	url, err := s.obj.PresignGet(c.Request().Context(), key, 5*time.Minute)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, echo.Map{"error": err.Error()})
	}
	c.Response().Header().Set("X-Artifact-SHA256", sha)
	return c.Redirect(http.StatusFound, url)
}

// parseS3URI splits an "s3://bucket/key/path" URI. The version row stores
// these in canonical form (see objstore.PresignPut).
func parseS3URI(uri string) (bucket, key string, err error) {
	const prefix = "s3://"
	if !strings.HasPrefix(uri, prefix) {
		return "", "", fmt.Errorf("not an s3 uri: %q", uri)
	}
	rest := strings.TrimPrefix(uri, prefix)
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 || slash == len(rest)-1 {
		return "", "", fmt.Errorf("malformed s3 uri: %q", uri)
	}
	return rest[:slash], rest[slash+1:], nil
}

// --- publish (forwards to portal-api in M2; for M1 we just enforce auth) ---

func (s *server) publish(c echo.Context) error {
	// In M1 the canonical publish path is portal-api. skills-registry doesn't
	// accept direct writes — it's a read-mostly registry surface. We expose
	// 405 with a hint pointing publishers at portal-api so tooling discovers
	// the right endpoint instead of silently 401'ing.
	return c.JSON(http.StatusMethodNotAllowed, echo.Map{
		"error":  "direct publish disabled; use portal-api",
		"hint":   "POST /api/v1/packages/skill/{ns}/{name}/versions on portal-api",
		"reason": "single source of truth in M1; skills-registry is read-only.",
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
