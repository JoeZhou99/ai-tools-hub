// Package store is the typed database layer used by every portal-api handler.
// It wraps pgxpool with a small set of methods, keeping SQL out of the
// handler code.
//
// We use plain text-mapped queries here rather than sqlc-generated ones for
// M1 because the queries are small (~12) and readable; introducing sqlc adds
// a third toolchain dependency that doesn't pay off until we have many more
// queries. The migration to sqlc when that day comes is mechanical.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	cfg.MaxConns = 20
	cfg.MaxConnLifetime = time.Hour
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

// Ping is exposed for health checks.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// User represents a row in `users`.
type User struct {
	ID                     string
	Email                  string
	DisplayName            string
	AvatarURL              string
	IsAdmin                bool
	FeishuOpenID           string
	FeishuUnionID          string
	FeishuUserID           string
	RefreshTokenEncrypted  []byte
	RefreshTokenExpiresAt  *time.Time
	LastLoginAt            *time.Time
}

// userColumns is the canonical column list every User-returning query uses.
// Centralised so adding a field is a single edit per scan call site.
const userColumns = `id, email, display_name, avatar_url, is_admin,
	feishu_open_id, feishu_union_id, feishu_user_id,
	refresh_token_encrypted, refresh_token_expires_at, last_login_at`

func scanUser(row pgx.Row, u *User) error {
	var openID, unionID, fsUserID *string
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL, &u.IsAdmin,
		&openID, &unionID, &fsUserID,
		&u.RefreshTokenEncrypted, &u.RefreshTokenExpiresAt, &u.LastLoginAt); err != nil {
		return err
	}
	if openID != nil {
		u.FeishuOpenID = *openID
	}
	if unionID != nil {
		u.FeishuUnionID = *unionID
	}
	if fsUserID != nil {
		u.FeishuUserID = *fsUserID
	}
	return nil
}

// UpsertUser by email — used during dev-mode login. Returns the persisted row
// (id is generated server-side if the user is new).
func (s *Store) UpsertUser(ctx context.Context, email, displayName string) (*User, error) {
	q := `
		INSERT INTO users (id, email, display_name)
		VALUES ('u_' || encode(gen_random_bytes(8), 'hex'), $1, $2)
		ON CONFLICT (email) DO UPDATE
		  SET display_name = EXCLUDED.display_name,
		      updated_at = now()
		RETURNING ` + userColumns
	u := &User{}
	if err := scanUser(s.pool.QueryRow(ctx, q, email, displayName), u); err != nil {
		return nil, err
	}
	return u, nil
}

// FeishuIdentity is the input shape for UpsertUserByFeishu. Keeping it as
// a struct avoids a long positional argument list and makes call sites at
// the auth layer self-documenting.
type FeishuIdentity struct {
	OpenID                 string
	UnionID                string
	UserID                 string
	Email                  string // may be empty when scope not granted
	DisplayName            string
	AvatarURL              string
	RefreshTokenEncrypted  []byte
	RefreshTokenExpiresAt  time.Time
}

// UpsertUserByFeishu links a Feishu OAuth identity to a portal user row.
//
// open_id is the durable identity, not email — Feishu may decline to share
// email entirely, and users can change their corporate email. The three
// cases:
//
//  1. open_id already mapped — update mutable fields including refresh material.
//  2. open_id is new but the email matches a dev-mode user — attach Feishu identity.
//  3. neither — insert a new row, synthesising an email placeholder if Feishu
//     gave us none (the schema's NOT NULL constraint on email predates OAuth).
//
// Wrapped in a tx so concurrent first-time logins for the same person can't
// race into two rows.
func (s *Store) UpsertUserByFeishu(ctx context.Context, id FeishuIdentity) (*User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	email := id.Email
	if email == "" {
		// Synth placeholder keeps the NOT NULL constraint happy. We use a
		// reserved .feishu.local TLD so accidental email lookups won't match
		// a real corporate inbox.
		email = id.OpenID + "@feishu.local"
	}

	var refreshExp *time.Time
	if !id.RefreshTokenExpiresAt.IsZero() {
		refreshExp = &id.RefreshTokenExpiresAt
	}

	qByOpenID := `
		UPDATE users
		   SET email                    = $2,
		       display_name             = $3,
		       avatar_url               = $4,
		       feishu_union_id          = $5,
		       feishu_user_id           = $6,
		       refresh_token_encrypted  = $7,
		       refresh_token_expires_at = $8,
		       last_login_at            = now(),
		       updated_at               = now()
		 WHERE feishu_open_id = $1
		RETURNING ` + userColumns
	u := &User{}
	err = scanUser(tx.QueryRow(ctx, qByOpenID,
		id.OpenID, email, id.DisplayName, id.AvatarURL, nullable(id.UnionID),
		nullable(id.UserID), id.RefreshTokenEncrypted, refreshExp), u)
	if err == nil {
		return u, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	qLink := `
		INSERT INTO users (
			id, email, display_name, avatar_url,
			feishu_open_id, feishu_union_id, feishu_user_id,
			refresh_token_encrypted, refresh_token_expires_at, last_login_at
		)
		VALUES (
			'u_' || encode(gen_random_bytes(8), 'hex'),
			$1, $2, $3, $4, $5, $6, $7, $8, now()
		)
		ON CONFLICT (email) DO UPDATE
		  SET display_name             = EXCLUDED.display_name,
		      avatar_url               = EXCLUDED.avatar_url,
		      feishu_open_id           = EXCLUDED.feishu_open_id,
		      feishu_union_id          = EXCLUDED.feishu_union_id,
		      feishu_user_id           = EXCLUDED.feishu_user_id,
		      refresh_token_encrypted  = EXCLUDED.refresh_token_encrypted,
		      refresh_token_expires_at = EXCLUDED.refresh_token_expires_at,
		      last_login_at            = now(),
		      updated_at               = now()
		RETURNING ` + userColumns
	if err := scanUser(tx.QueryRow(ctx, qLink,
		email, id.DisplayName, id.AvatarURL,
		id.OpenID, nullable(id.UnionID), nullable(id.UserID),
		id.RefreshTokenEncrypted, refreshExp), u); err != nil {
		return nil, err
	}
	return u, tx.Commit(ctx)
}

// PromoteFirstAdmin promotes a single user to admin status if and only if
// no admin currently exists in the system. Used by the auth layer on
// successful Feishu login to bootstrap the very first deployment without
// any out-of-band step. Returns (true, nil) when this call promoted the
// user, (false, nil) when an admin already exists.
func (s *Store) PromoteFirstAdmin(ctx context.Context, userID string) (bool, error) {
	q := `
		UPDATE users SET is_admin = true, updated_at = now()
		 WHERE id = $1
		   AND NOT EXISTS (SELECT 1 FROM users WHERE is_admin = true)
		RETURNING id`
	var id string
	err := s.pool.QueryRow(ctx, q, userID).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	q := `SELECT ` + userColumns + ` FROM users WHERE id = $1`
	u := &User{}
	if err := scanUser(s.pool.QueryRow(ctx, q, id), u); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return u, nil
}

// UpdateUserSession refreshes the stored refresh_token and avatar/name on
// every silent refresh. Avoids overwriting feishu_open_id (the identity).
func (s *Store) UpdateUserSession(ctx context.Context, userID, displayName, avatarURL string, refreshEnc []byte, refreshExp time.Time) error {
	q := `
		UPDATE users
		   SET display_name             = $2,
		       avatar_url               = $3,
		       refresh_token_encrypted  = $4,
		       refresh_token_expires_at = $5,
		       last_login_at            = now(),
		       updated_at               = now()
		 WHERE id = $1`
	var expArg any
	if !refreshExp.IsZero() {
		expArg = refreshExp
	}
	_, err := s.pool.Exec(ctx, q, userID, displayName, avatarURL, refreshEnc, expArg)
	return err
}

// Package represents a row in `packages`.
type Package struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"` // mcp | skill
	Namespace   string    `json:"namespace"`
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name"`
	Description string    `json:"description"`
	Visibility  string    `json:"visibility"`
	OwnerTeam   string    `json:"owner_team"`
	Tags        []string  `json:"tags"`
	UpdatedAt   time.Time `json:"updated_at"`
	LatestVer   string    `json:"latest,omitempty"` // populated by ListPackages
}

func (s *Store) ListPackages(ctx context.Context, kind, query string, limit int) ([]*Package, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT
		  p.id, p.kind, p.namespace, p.name, p.display_name, p.description,
		  p.visibility, p.owner_team, p.tags, p.updated_at,
		  COALESCE((
		    SELECT semver FROM versions
		      WHERE package_id = p.id AND status = 'published'
		      ORDER BY published_at DESC LIMIT 1
		  ), '')
		FROM packages p
		WHERE ($1 = '' OR p.kind = $1)
		  AND ($2 = '' OR p.display_name ILIKE '%' || $2 || '%' OR p.description ILIKE '%' || $2 || '%')
		ORDER BY p.updated_at DESC
		LIMIT $3`
	rows, err := s.pool.Query(ctx, q, kind, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Package
	for rows.Next() {
		p := &Package{}
		if err := rows.Scan(
			&p.ID, &p.Kind, &p.Namespace, &p.Name, &p.DisplayName, &p.Description,
			&p.Visibility, &p.OwnerTeam, &p.Tags, &p.UpdatedAt, &p.LatestVer,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPackage(ctx context.Context, kind, ns, name string) (*Package, error) {
	const q = `
		SELECT id, kind, namespace, name, display_name, description, visibility,
		       owner_team, tags, updated_at,
		       COALESCE((
		         SELECT semver FROM versions
		           WHERE package_id = packages.id AND status = 'published'
		           ORDER BY published_at DESC LIMIT 1
		       ), '')
		FROM packages
		WHERE kind = $1 AND namespace = $2 AND name = $3`
	row := s.pool.QueryRow(ctx, q, kind, ns, name)
	p := &Package{}
	if err := row.Scan(
		&p.ID, &p.Kind, &p.Namespace, &p.Name, &p.DisplayName, &p.Description,
		&p.Visibility, &p.OwnerTeam, &p.Tags, &p.UpdatedAt, &p.LatestVer,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return p, nil
}

// UpsertPackage creates or updates the package row. The package id ("p_xxx")
// is regenerated only on insert.
func (s *Store) UpsertPackage(ctx context.Context, p *Package) (string, error) {
	const q = `
		INSERT INTO packages (id, kind, namespace, name, display_name, description, visibility, owner_team, tags)
		VALUES ('p_' || encode(gen_random_bytes(8), 'hex'), $1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (kind, namespace, name) DO UPDATE
		  SET display_name = EXCLUDED.display_name,
		      description  = EXCLUDED.description,
		      visibility   = EXCLUDED.visibility,
		      tags         = EXCLUDED.tags,
		      updated_at   = now()
		RETURNING id`
	var id string
	err := s.pool.QueryRow(ctx, q,
		p.Kind, p.Namespace, p.Name, p.DisplayName, p.Description, p.Visibility, p.OwnerTeam, p.Tags,
	).Scan(&id)
	return id, err
}

// Version is a row in `versions` joined with light package context.
type Version struct {
	ID          string          `json:"id"`
	PackageID   string          `json:"package_id"`
	Semver      string          `json:"semver"`
	Manifest    json.RawMessage `json:"manifest"` // raw JSON; marshaled verbatim, NOT base64
	ArtifactURI string          `json:"artifact_uri"`
	ArtifactSHA string          `json:"artifact_sha"`
	Status      string          `json:"status"`
	PublishedAt *time.Time      `json:"published_at,omitempty"`
	Signature   *string         `json:"signature,omitempty"`
	SbomURL     *string         `json:"sbom_url,omitempty"`
	ScanResult  json.RawMessage `json:"scan_result,omitempty"`

	// Publisher fields are populated only by ListVersions / GetVersion
	// (the per-package views the detail page hits). Internal write paths
	// that round-trip Version through CreateVersion don't care.
	PublishedByEmail     *string `json:"published_by_email,omitempty"`
	PublishedByName      *string `json:"published_by_name,omitempty"`
	PublishedByFeishuOID *string `json:"published_by_feishu_open_id,omitempty"`
}

func (s *Store) ListVersions(ctx context.Context, packageID string) ([]*Version, error) {
	const q = `
		SELECT v.id, v.package_id, v.semver, v.manifest, v.artifact_uri, v.artifact_sha,
		       v.status, v.published_at, v.signature, v.sbom_url, v.scan_result,
		       u.email, u.display_name, u.feishu_open_id
		FROM versions v
		LEFT JOIN users u ON u.id = v.published_by
		WHERE v.package_id = $1
		ORDER BY v.created_at DESC`
	rows, err := s.pool.Query(ctx, q, packageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Version
	for rows.Next() {
		v := &Version{}
		if err := rows.Scan(&v.ID, &v.PackageID, &v.Semver, &v.Manifest,
			&v.ArtifactURI, &v.ArtifactSHA, &v.Status, &v.PublishedAt,
			&v.Signature, &v.SbomURL, &v.ScanResult,
			&v.PublishedByEmail, &v.PublishedByName, &v.PublishedByFeishuOID); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) GetVersionByID(ctx context.Context, id string) (*Version, error) {
	const q = `
		SELECT id, package_id, semver, manifest, artifact_uri, artifact_sha, status, published_at,
		       signature, sbom_url, scan_result
		FROM versions WHERE id = $1`
	row := s.pool.QueryRow(ctx, q, id)
	v := &Version{}
	if err := row.Scan(&v.ID, &v.PackageID, &v.Semver, &v.Manifest,
		&v.ArtifactURI, &v.ArtifactSHA, &v.Status, &v.PublishedAt,
		&v.Signature, &v.SbomURL, &v.ScanResult); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return v, nil
}

func (s *Store) GetVersion(ctx context.Context, packageID, semver string) (*Version, error) {
	const q = `
		SELECT id, package_id, semver, manifest, artifact_uri, artifact_sha, status, published_at,
		       signature, sbom_url, scan_result
		FROM versions
		WHERE package_id = $1 AND semver = $2`
	row := s.pool.QueryRow(ctx, q, packageID, semver)
	v := &Version{}
	if err := row.Scan(&v.ID, &v.PackageID, &v.Semver, &v.Manifest,
		&v.ArtifactURI, &v.ArtifactSHA, &v.Status, &v.PublishedAt,
		&v.Signature, &v.SbomURL, &v.ScanResult); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return v, nil
}

// CreateVersion inserts a new version row in the `published` state. M1 keeps
// the publish path simple — full approval workflow lands in M3.
func (s *Store) CreateVersion(ctx context.Context, v *Version, publishedBy string) error {
	const q = `
		INSERT INTO versions (id, package_id, semver, manifest, artifact_uri, artifact_sha,
		                     status, published_by, published_at)
		VALUES ('v_' || encode(gen_random_bytes(8), 'hex'),
		        $1, $2, $3, $4, $5, 'published', $6, now())
		RETURNING id`
	return s.pool.QueryRow(ctx, q,
		v.PackageID, v.Semver, v.Manifest, v.ArtifactURI, v.ArtifactSHA, publishedBy,
	).Scan(&v.ID)
}

// CreateInstallToken stores a hashed token; returns the row id only — the
// caller already holds the plaintext.
func (s *Store) CreateInstallToken(ctx context.Context, userID, versionID, tokenHash string, ttl time.Duration) (string, time.Time, error) {
	exp := time.Now().Add(ttl)
	const q = `
		INSERT INTO install_tokens (id, user_id, version_id, token_hash, expires_at)
		VALUES ('it_' || encode(gen_random_bytes(8), 'hex'), $1, $2, $3, $4)
		RETURNING id`
	var id string
	if err := s.pool.QueryRow(ctx, q, userID, versionID, tokenHash, exp).Scan(&id); err != nil {
		return "", time.Time{}, err
	}
	return id, exp, nil
}

// ConsumeInstallToken returns the version_id if the token is valid and not yet
// consumed, then marks it consumed in a single transaction.
func (s *Store) ConsumeInstallToken(ctx context.Context, tokenHash string) (string, error) {
	const q = `
		UPDATE install_tokens
		   SET consumed_at = now()
		 WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > now()
		RETURNING version_id`
	var versionID string
	err := s.pool.QueryRow(ctx, q, tokenHash).Scan(&versionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return versionID, nil
}

// SubscriptionDetail joins a subscription row with the package metadata
// every consumer needs to act on it (project the sub into an install).
type SubscriptionDetail struct {
	UserID    string
	PackageID string
	Kind      string
	Namespace string
	Name      string
	IDE       string // cursor | codex | claude | copilot | any
	LatestVer string
	CreatedAt time.Time
}

// AddSubscription is idempotent — the (user, package, ide) primary key makes
// double-subscribes a no-op.
func (s *Store) AddSubscription(ctx context.Context, userID, packageID, ide string) error {
	const q = `
		INSERT INTO subscriptions (user_id, package_id, ide)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, package_id, ide) DO NOTHING`
	_, err := s.pool.Exec(ctx, q, userID, packageID, ide)
	return err
}

// RemoveSubscription returns true if a row was actually deleted.
func (s *Store) RemoveSubscription(ctx context.Context, userID, packageID, ide string) (bool, error) {
	const q = `
		DELETE FROM subscriptions
		WHERE user_id = $1 AND package_id = $2 AND ide = $3`
	tag, err := s.pool.Exec(ctx, q, userID, packageID, ide)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ListSubscriptionsForUser returns every subscription for `userID`, joined
// with the latest published version of each package so the caller can
// install the right semver in a single round-trip.
func (s *Store) ListSubscriptionsForUser(ctx context.Context, userID string) ([]*SubscriptionDetail, error) {
	const q = `
		SELECT
		  s.user_id, s.package_id, p.kind, p.namespace, p.name, s.ide,
		  COALESCE((
		    SELECT semver FROM versions
		      WHERE package_id = p.id AND status = 'published'
		      ORDER BY published_at DESC LIMIT 1
		  ), ''),
		  s.created_at
		FROM subscriptions s
		JOIN packages p ON p.id = s.package_id
		WHERE s.user_id = $1
		ORDER BY p.kind, p.namespace, p.name, s.ide`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SubscriptionDetail
	for rows.Next() {
		d := &SubscriptionDetail{}
		if err := rows.Scan(&d.UserID, &d.PackageID, &d.Kind, &d.Namespace,
			&d.Name, &d.IDE, &d.LatestVer, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AuditAppend writes a structured audit row.
func (s *Store) AuditAppend(ctx context.Context, actor, action, target string, metadata []byte) error {
	const q = `INSERT INTO audit_events (actor_id, action, target, metadata) VALUES ($1, $2, $3, COALESCE($4::jsonb, '{}'::jsonb))`
	_, err := s.pool.Exec(ctx, q, nullable(actor), action, target, metadata)
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ErrNotFound is returned when a single-row query yields no rows. Callers
// translate it into a 404 in the API layer.
var ErrNotFound = errors.New("store: not found")

// ---------------------------------------------------------------------------
// Teams
// ---------------------------------------------------------------------------

// Team represents a row in `teams`.
type Team struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

// TeamMember joins a team_memberships row with user info.
type TeamMember struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"` // member, maintainer, owner
}

func (s *Store) CreateTeam(ctx context.Context, slug, displayName string) (*Team, error) {
	const q = `
		INSERT INTO teams (id, slug, display_name)
		VALUES ('t_' || encode(gen_random_bytes(8), 'hex'), $1, $2)
		RETURNING id, slug, display_name, created_at`
	t := &Team{}
	err := s.pool.QueryRow(ctx, q, slug, displayName).Scan(&t.ID, &t.Slug, &t.DisplayName, &t.CreatedAt)
	return t, err
}

func (s *Store) GetTeamBySlug(ctx context.Context, slug string) (*Team, error) {
	const q = `SELECT id, slug, display_name, created_at FROM teams WHERE slug = $1`
	t := &Team{}
	if err := s.pool.QueryRow(ctx, q, slug).Scan(&t.ID, &t.Slug, &t.DisplayName, &t.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return t, nil
}

func (s *Store) ListTeams(ctx context.Context) ([]*Team, error) {
	const q = `SELECT id, slug, display_name, created_at FROM teams ORDER BY slug`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Team
	for rows.Next() {
		t := &Team{}
		if err := rows.Scan(&t.ID, &t.Slug, &t.DisplayName, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) ListTeamMembers(ctx context.Context, teamID string) ([]*TeamMember, error) {
	const q = `
		SELECT u.id, u.email, u.display_name, tm.role
		FROM team_memberships tm
		JOIN users u ON u.id = tm.user_id
		WHERE tm.team_id = $1
		ORDER BY tm.role, u.display_name`
	rows, err := s.pool.Query(ctx, q, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*TeamMember
	for rows.Next() {
		m := &TeamMember{}
		if err := rows.Scan(&m.UserID, &m.Email, &m.DisplayName, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) AddTeamMember(ctx context.Context, teamID, userID, role string) error {
	const q = `
		INSERT INTO team_memberships (user_id, team_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, team_id) DO UPDATE SET role = EXCLUDED.role`
	_, err := s.pool.Exec(ctx, q, userID, teamID, role)
	return err
}

func (s *Store) RemoveTeamMember(ctx context.Context, teamID, userID string) (bool, error) {
	const q = `DELETE FROM team_memberships WHERE team_id = $1 AND user_id = $2`
	tag, err := s.pool.Exec(ctx, q, teamID, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ListTeamsForUser returns all teams the user belongs to.
func (s *Store) ListTeamsForUser(ctx context.Context, userID string) ([]*Team, error) {
	const q = `
		SELECT t.id, t.slug, t.display_name, t.created_at
		FROM teams t
		JOIN team_memberships tm ON tm.team_id = t.id
		WHERE tm.user_id = $1
		ORDER BY t.slug`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Team
	for rows.Next() {
		t := &Team{}
		if err := rows.Scan(&t.ID, &t.Slug, &t.DisplayName, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Version yanking
// ---------------------------------------------------------------------------

// YankVersion marks a published version as yanked. Only published versions
// can be yanked. Returns ErrNotFound if the version doesn't exist or isn't
// in the published state.
func (s *Store) YankVersion(ctx context.Context, packageID, semver, reason string) error {
	const q = `
		UPDATE versions
		SET status = 'yanked', yanked_at = now(), yank_reason = $3
		WHERE package_id = $1 AND semver = $2 AND status = 'published'`
	tag, err := s.pool.Exec(ctx, q, packageID, semver, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UnYankVersion restores a yanked version back to published.
func (s *Store) UnYankVersion(ctx context.Context, packageID, semver string) error {
	const q = `
		UPDATE versions
		SET status = 'published', yanked_at = NULL, yank_reason = NULL
		WHERE package_id = $1 AND semver = $2 AND status = 'yanked'`
	tag, err := s.pool.Exec(ctx, q, packageID, semver)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Approval workflow
// ---------------------------------------------------------------------------

// Approval represents a row in `approvals`. Two flavors share this table:
//
//   - Legacy webhook-flow rows: VersionID is set, RequesterID and the
//     Form* fields are nil. ApproveByInstanceCode flips both the row and
//     the version. Kept working for backwards compat — see migration 0007.
//
//   - Pull-flow rows: RequesterID + Form* are set, VersionID is nil until
//     the user retries publish with an APPROVED form-matching state, at
//     which point ConsumeApproval stamps UsedAt + UsedForVersionID.
type Approval struct {
	ID                 string     `json:"id"`
	VersionID          *string    `json:"version_id,omitempty"`
	State              string     `json:"state"` // pending, approved, rejected
	ReviewerID         *string    `json:"reviewer_id,omitempty"`
	Comment            string     `json:"comment"`
	FeishuInstanceCode *string    `json:"feishu_instance_code,omitempty"`
	DecidedAt          *time.Time `json:"decided_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`

	// Pull-flow fields (migration 0007). Nil on legacy rows.
	RequesterID      *string    `json:"requester_id,omitempty"`
	FormKind         *string    `json:"form_kind,omitempty"`
	FormNamespace    *string    `json:"form_namespace,omitempty"`
	FormName         *string    `json:"form_name,omitempty"`
	FormVersion      *string    `json:"form_version,omitempty"`
	UsedAt           *time.Time `json:"used_at,omitempty"`
	UsedForVersionID *string    `json:"used_for_version_id,omitempty"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
}

// CreateVersionPending inserts a new version in the `pending` state. The
// version waits for an approval before transitioning to `published`.
func (s *Store) CreateVersionPending(ctx context.Context, v *Version, publishedBy string) error {
	const q = `
		INSERT INTO versions (id, package_id, semver, manifest, artifact_uri, artifact_sha,
		                     status, published_by)
		VALUES ('v_' || encode(gen_random_bytes(8), 'hex'),
		        $1, $2, $3, $4, $5, 'pending', $6)
		RETURNING id`
	return s.pool.QueryRow(ctx, q,
		v.PackageID, v.Semver, v.Manifest, v.ArtifactURI, v.ArtifactSHA, publishedBy,
	).Scan(&v.ID)
}

// CreateApproval inserts a pending approval row linked to a version and a
// Feishu approval instance.
func (s *Store) CreateApproval(ctx context.Context, versionID, feishuInstanceCode string) (string, error) {
	const q = `
		INSERT INTO approvals (id, version_id, state, feishu_instance_code)
		VALUES ('apr_' || encode(gen_random_bytes(8), 'hex'), $1, 'pending', $2)
		RETURNING id`
	var id string
	err := s.pool.QueryRow(ctx, q, versionID, nullable(feishuInstanceCode)).Scan(&id)
	return id, err
}

// ApproveByInstanceCode atomically transitions a pending approval to
// approved and the corresponding version to published.
func (s *Store) ApproveByInstanceCode(ctx context.Context, instanceCode string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const qApproval = `
		UPDATE approvals SET state = 'approved', decided_at = now()
		WHERE feishu_instance_code = $1 AND state = 'pending'
		RETURNING version_id`
	var versionID string
	if err := tx.QueryRow(ctx, qApproval, instanceCode).Scan(&versionID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}

	const qVersion = `
		UPDATE versions SET status = 'published', published_at = now()
		WHERE id = $1 AND status = 'pending'`
	if _, err := tx.Exec(ctx, qVersion, versionID); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}
	return versionID, nil
}

// RejectByInstanceCode atomically transitions a pending approval to
// rejected and the corresponding version back to draft.
func (s *Store) RejectByInstanceCode(ctx context.Context, instanceCode string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const qApproval = `
		UPDATE approvals SET state = 'rejected', decided_at = now()
		WHERE feishu_instance_code = $1 AND state = 'pending'
		RETURNING version_id`
	var versionID string
	if err := tx.QueryRow(ctx, qApproval, instanceCode).Scan(&versionID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}

	const qVersion = `
		UPDATE versions SET status = 'draft'
		WHERE id = $1 AND status = 'pending'`
	if _, err := tx.Exec(ctx, qVersion, versionID); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}
	return versionID, nil
}

// ApprovalWithContext joins an approval with package/version context for UI.
type ApprovalWithContext struct {
	Approval
	PackageKind      string `json:"package_kind"`
	PackageNamespace string `json:"package_namespace"`
	PackageName      string `json:"package_name"`
	PackageDisplay   string `json:"package_display_name"`
	VersionSemver    string `json:"version_semver"`
	PublishedByEmail string `json:"published_by_email"`
}

// ListApprovals returns approvals joined with package/version context.
// An empty state returns all approvals; otherwise filters by state.
//
// Approvals come in two shapes (migration 0007):
//
//   - Consumed (pull) or webhook-era rows have a non-null version_id, and
//     the JOIN below produces package/version columns.
//   - Pull-flow rows that aren't yet consumed have version_id NULL. For
//     those, the package/version columns come back as empty strings and
//     the caller (UI) should fall back to the form_kind / form_namespace /
//     form_name / form_version fields on the Approval row itself. Mixing
//     the two via COALESCE made the previous shape ambiguous — leave it
//     to the caller to pick the right source.
func (s *Store) ListApprovals(ctx context.Context, state string) ([]*ApprovalWithContext, error) {
	const q = `
		SELECT
		  a.id, a.version_id, a.state, a.reviewer_id, a.comment,
		  a.feishu_instance_code, a.decided_at, a.created_at,
		  a.requester_id, a.form_kind, a.form_namespace, a.form_name,
		  a.form_version, a.used_at, a.used_for_version_id, a.expires_at,
		  COALESCE(p.kind, ''),
		  COALESCE(p.namespace, ''),
		  COALESCE(p.name, ''),
		  COALESCE(p.display_name, ''),
		  COALESCE(v.semver, ''),
		  COALESCE(u_published.email, u_requester.email, '')
		FROM approvals a
		LEFT JOIN versions v ON v.id = a.version_id
		LEFT JOIN packages p ON p.id = v.package_id
		LEFT JOIN users u_published ON u_published.id = v.published_by
		LEFT JOIN users u_requester ON u_requester.id = a.requester_id
		WHERE ($1 = '' OR a.state = $1)
		ORDER BY a.created_at DESC
		LIMIT 100`
	rows, err := s.pool.Query(ctx, q, state)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ApprovalWithContext
	for rows.Next() {
		a := &ApprovalWithContext{}
		if err := rows.Scan(
			&a.ID, &a.VersionID, &a.State, &a.ReviewerID, &a.Comment,
			&a.FeishuInstanceCode, &a.DecidedAt, &a.CreatedAt,
			&a.RequesterID, &a.FormKind, &a.FormNamespace, &a.FormName,
			&a.FormVersion, &a.UsedAt, &a.UsedForVersionID, &a.ExpiresAt,
			&a.PackageKind, &a.PackageNamespace, &a.PackageName, &a.PackageDisplay,
			&a.VersionSemver, &a.PublishedByEmail,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetApprovalByVersionID returns the most recent approval for a version.
// Only returns rows that actually have a version_id (legacy webhook flow
// or pull-flow rows that have been consumed). Pre-consume pull-flow rows
// have NULL version_id and are queried via GetActiveApprovalByRequester.
func (s *Store) GetApprovalByVersionID(ctx context.Context, versionID string) (*Approval, error) {
	const q = `
		SELECT id, version_id, state, reviewer_id, comment,
		       feishu_instance_code, decided_at, created_at,
		       requester_id, form_kind, form_namespace, form_name,
		       form_version, used_at, used_for_version_id, expires_at
		FROM approvals
		WHERE version_id = $1
		ORDER BY created_at DESC
		LIMIT 1`
	row := s.pool.QueryRow(ctx, q, versionID)
	a := &Approval{}
	if err := row.Scan(&a.ID, &a.VersionID, &a.State, &a.ReviewerID,
		&a.Comment, &a.FeishuInstanceCode, &a.DecidedAt, &a.CreatedAt,
		&a.RequesterID, &a.FormKind, &a.FormNamespace, &a.FormName,
		&a.FormVersion, &a.UsedAt, &a.UsedForVersionID, &a.ExpiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return a, nil
}

// ---------------------------------------------------------------------------
// Approval workflow — pull-mode helpers (migration 0007)
// ---------------------------------------------------------------------------

// GetActiveApprovalByRequester returns the requester's single active
// publish approval — either pending, or approved-but-not-yet-used. Returns
// ErrNotFound if the user has no active row. The unique partial index
// `approvals_one_active_per_user_idx` guarantees at most one such row.
func (s *Store) GetActiveApprovalByRequester(ctx context.Context, requesterID string) (*Approval, error) {
	const q = `
		SELECT id, version_id, state, reviewer_id, comment,
		       feishu_instance_code, decided_at, created_at,
		       requester_id, form_kind, form_namespace, form_name,
		       form_version, used_at, used_for_version_id, expires_at
		FROM approvals
		WHERE requester_id = $1
		  AND (state = 'pending' OR (state = 'approved' AND used_at IS NULL))
		LIMIT 1`
	row := s.pool.QueryRow(ctx, q, requesterID)
	a := &Approval{}
	if err := row.Scan(
		&a.ID, &a.VersionID, &a.State, &a.ReviewerID, &a.Comment,
		&a.FeishuInstanceCode, &a.DecidedAt, &a.CreatedAt,
		&a.RequesterID, &a.FormKind, &a.FormNamespace, &a.FormName,
		&a.FormVersion, &a.UsedAt, &a.UsedForVersionID, &a.ExpiresAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return a, nil
}

// CreatePublishApproval inserts a pull-flow approval row in the pending
// state. version_id is left NULL — it gets stamped when the user retries
// publish and we observe APPROVED + form match.
func (s *Store) CreatePublishApproval(
	ctx context.Context,
	requesterID, feishuInstanceCode, formKind, formNS, formName, formVersion string,
	expiresAt time.Time,
) (string, error) {
	const q = `
		INSERT INTO approvals (
		  id, state, feishu_instance_code,
		  requester_id, form_kind, form_namespace, form_name, form_version, expires_at
		) VALUES (
		  'apr_' || encode(gen_random_bytes(8), 'hex'), 'pending', $1,
		  $2, $3, $4, $5, $6, $7
		)
		RETURNING id`
	var id string
	err := s.pool.QueryRow(ctx, q,
		feishuInstanceCode, requesterID, formKind, formNS, formName, formVersion, expiresAt,
	).Scan(&id)
	return id, err
}

// MarkApprovalApproved flips a pending pull-flow row to approved without
// touching the versions table (no version exists yet in the pull flow).
// Safe to call on legacy rows too — the version stays pending and the
// next publish retry will consume the approval normally.
func (s *Store) MarkApprovalApproved(ctx context.Context, instanceCode string) error {
	const q = `
		UPDATE approvals SET state = 'approved', decided_at = now()
		WHERE feishu_instance_code = $1 AND state = 'pending'`
	tag, err := s.pool.Exec(ctx, q, instanceCode)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkApprovalRejected flips a pending pull-flow row to rejected. Same
// no-side-effects shape as MarkApprovalApproved.
func (s *Store) MarkApprovalRejected(ctx context.Context, instanceCode string) error {
	const q = `
		UPDATE approvals SET state = 'rejected', decided_at = now()
		WHERE feishu_instance_code = $1 AND state = 'pending'`
	tag, err := s.pool.Exec(ctx, q, instanceCode)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ConsumeApproval atomically stamps an approved-but-unused row as used and
// links it to the newly-created version. Idempotency is enforced by the
// `used_at IS NULL` guard plus the partial unique index: if two concurrent
// publish calls race, only one UPDATE matches and the other gets
// ErrNotFound (the caller surfaces it as a 409).
func (s *Store) ConsumeApproval(ctx context.Context, approvalID, versionID string) error {
	const q = `
		UPDATE approvals
		SET used_at = now(), used_for_version_id = $2, version_id = $2
		WHERE id = $1 AND state = 'approved' AND used_at IS NULL`
	tag, err := s.pool.Exec(ctx, q, approvalID, versionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Install events (per-package, per-IDE usage telemetry)
// ---------------------------------------------------------------------------

// InstallEventInput is the row shape InsertInstallEvent persists. Caller
// (the api layer) resolves package_id and an optional version_id before
// calling — the store doesn't go back to the network. VersionID is a
// *string so the api can pass nil when the manifest didn't pin a semver
// or the version row was deleted between the CLI's GetVersion and the
// install-events POST (a real race in pull-only flows).
type InstallEventInput struct {
	UserID    string
	PackageID string
	VersionID *string
	Kind      string
	IDE       string
	Scope     string
	Source    string // "install" or "sync"
}

// InsertInstallEvent records one successful install/sync write. Caller
// must have already validated the enum-shaped fields against the schema's
// CHECK constraints; we surface the constraint violation as a wrapped
// error otherwise. Single statement, no transaction.
func (s *Store) InsertInstallEvent(ctx context.Context, in InstallEventInput) error {
	const q = `
		INSERT INTO install_events (
		  user_id, package_id, version_id, kind, ide, scope, source
		) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := s.pool.Exec(ctx, q,
		nullable(in.UserID),
		in.PackageID,
		in.VersionID,
		in.Kind,
		in.IDE,
		in.Scope,
		in.Source,
	)
	if err != nil {
		return fmt.Errorf("insert install_event: %w", err)
	}
	return nil
}

// CountInstallsInWindow returns the number of install_events rows for a
// package whose ts falls within the last `window` (e.g. 30 * 24h for the
// detail page's "installs in the last 30 days" pill).
//
// The detail handler calls this once per page render. With the
// (package_id, ts DESC) index this is an index-only COUNT — fast enough
// not to need a denormalized counter even at moderate scale. Revisit if
// the events table grows past tens of millions of rows.
func (s *Store) CountInstallsInWindow(ctx context.Context, packageID string, window time.Duration) (int, error) {
	const q = `
		SELECT COUNT(*)::int
		FROM install_events
		WHERE package_id = $1 AND ts > now() - $2::interval`
	var count int
	// pgx passes time.Duration as the Postgres interval text "Ns" — works
	// for durations measured in seconds. window is a Duration, not a
	// pretty string, so cast.
	if err := s.pool.QueryRow(ctx, q, packageID, fmt.Sprintf("%d seconds", int(window.Seconds()))).Scan(&count); err != nil {
		return 0, fmt.Errorf("count install_events: %w", err)
	}
	return count, nil
}

// ---------------------------------------------------------------------------
// Platform settings (simple key-value)
// ---------------------------------------------------------------------------

// GetPlatformSetting reads a value from platform_settings.
func (s *Store) GetPlatformSetting(ctx context.Context, key string) (string, error) {
	const q = `SELECT value FROM platform_settings WHERE key = $1`
	var val string
	if err := s.pool.QueryRow(ctx, q, key).Scan(&val); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return val, nil
}

// SetPlatformSetting upserts a value into platform_settings.
func (s *Store) SetPlatformSetting(ctx context.Context, key, value string) error {
	const q = `
		INSERT INTO platform_settings (key, value)
		VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE
		  SET value = EXCLUDED.value, updated_at = now()`
	_, err := s.pool.Exec(ctx, q, key, value)
	return err
}
