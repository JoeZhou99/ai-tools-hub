// Test-only helpers — kept in a _test.go file so they're not part of the
// production binary.
package store

import (
	"context"
	"testing"
)

// TruncateForTest wipes the rows the auth/refresh tests poke at. Visibility
// scoped through *testing.T so non-test code can't call this by accident.
func TruncateForTest(t testing.TB, s *Store) {
	t.Helper()
	_, err := s.pool.Exec(context.Background(), `DELETE FROM audit_events; DELETE FROM users`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
}
