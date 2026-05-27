package store

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"strings"
)

// migrations are embedded into the binary so we never depend on the
// filesystem layout in production. Files are read in lexical order; they
// must be idempotent (use IF NOT EXISTS / ON CONFLICT) since we have no
// migration-tracking table yet (a single 0001 forever is fine in M1).
//
//go:embed migrations/*.up.sql
var migrationsFS embed.FS

// Migrate applies every embedded *.up.sql file in order. Re-running it on a
// healthy database is a no-op thanks to the IF NOT EXISTS clauses in the
// schema. M2 swaps this for golang-migrate with a versions table once we
// have backfills that aren't safe to re-run.
func (s *Store) Migrate(ctx context.Context) error {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".up.sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		body, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if _, err := s.pool.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
	}
	return nil
}

// Seed loads the optional seed.sql; missing file is not an error so the same
// binary works in production where seed data is unwanted.
//
//go:embed seed/seed.sql
var seedFS embed.FS

func (s *Store) Seed(ctx context.Context) error {
	body, err := seedFS.ReadFile("seed/seed.sql")
	if err != nil {
		return nil
	}
	if _, err := s.pool.Exec(ctx, string(body)); err != nil {
		return fmt.Errorf("apply seed: %w", err)
	}
	return nil
}
