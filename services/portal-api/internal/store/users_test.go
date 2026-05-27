package store

import (
	"context"
	"os"
	"testing"
	"time"
)

// dsn from env, skip if absent — these are integration tests that need a
// real postgres. Local docker-compose stack on :55434 satisfies this.
func testDSN(t *testing.T) string {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:55434/ai_tools_hub?sslmode=disable"
	}
	return dsn
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	st, err := New(ctx, testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func cleanUsers(t *testing.T, st *Store) {
	_, err := st.pool.Exec(context.Background(), `DELETE FROM audit_events; DELETE FROM users`)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
}

func TestUpsertUserByFeishu_InsertsNewRow(t *testing.T) {
	st := newTestStore(t)
	cleanUsers(t, st)
	ctx := context.Background()

	u, err := st.UpsertUserByFeishu(ctx, FeishuIdentity{
		OpenID:      "ou_test_open_1",
		UnionID:     "on_test_union_1",
		UserID:      "u_short_1",
		Email:       "alice@corp.com",
		DisplayName: "Alice",
		AvatarURL:   "https://cdn/a.png",
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if u.Email != "alice@corp.com" || u.DisplayName != "Alice" {
		t.Fatalf("unexpected row: %+v", u)
	}
	if u.FeishuOpenID != "ou_test_open_1" {
		t.Fatalf("open_id not persisted: %q", u.FeishuOpenID)
	}
}

func TestUpsertUserByFeishu_UpdatesExistingByOpenID(t *testing.T) {
	st := newTestStore(t)
	cleanUsers(t, st)
	ctx := context.Background()

	_, err := st.UpsertUserByFeishu(ctx, FeishuIdentity{
		OpenID: "ou_x", Email: "old@corp.com", DisplayName: "Old Name",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Second login: name changed, email rotated (Feishu allows email changes).
	u, err := st.UpsertUserByFeishu(ctx, FeishuIdentity{
		OpenID: "ou_x", Email: "new@corp.com", DisplayName: "New Name",
	})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "new@corp.com" || u.DisplayName != "New Name" {
		t.Fatalf("update didn't take: %+v", u)
	}

	// Only one row in users with that open_id.
	var n int
	if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE feishu_open_id = $1`, "ou_x").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected exactly 1 row, got %d", n)
	}
}

func TestUpsertUserByFeishu_AttachesToExistingEmail(t *testing.T) {
	st := newTestStore(t)
	cleanUsers(t, st)
	ctx := context.Background()

	// Pre-existing dev-mode user (no Feishu identity).
	dev, err := st.UpsertUser(ctx, "carol@corp.com", "Carol")
	if err != nil {
		t.Fatal(err)
	}

	// First Feishu login uses the same email → should attach, not duplicate.
	linked, err := st.UpsertUserByFeishu(ctx, FeishuIdentity{
		OpenID: "ou_carol", Email: "carol@corp.com", DisplayName: "Carol",
	})
	if err != nil {
		t.Fatal(err)
	}
	if linked.ID != dev.ID {
		t.Fatalf("expected same row id, got %q vs %q", linked.ID, dev.ID)
	}
	if linked.FeishuOpenID != "ou_carol" {
		t.Fatalf("open_id not attached: %+v", linked)
	}
}

func TestUpsertUserByFeishu_HandlesMissingEmail(t *testing.T) {
	st := newTestStore(t)
	cleanUsers(t, st)
	ctx := context.Background()

	// Feishu app without email scope: empty email.
	u, err := st.UpsertUserByFeishu(ctx, FeishuIdentity{
		OpenID: "ou_noemail", DisplayName: "钱磊",
	})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "ou_noemail@feishu.local" {
		t.Fatalf("expected synthetic placeholder, got %q", u.Email)
	}
}

func TestPromoteFirstAdmin(t *testing.T) {
	st := newTestStore(t)
	cleanUsers(t, st)
	ctx := context.Background()

	a, _ := st.UpsertUserByFeishu(ctx, FeishuIdentity{OpenID: "ou_a", Email: "a@x", DisplayName: "A"})
	b, _ := st.UpsertUserByFeishu(ctx, FeishuIdentity{OpenID: "ou_b", Email: "b@x", DisplayName: "B"})

	ok, err := st.PromoteFirstAdmin(ctx, a.ID)
	if err != nil || !ok {
		t.Fatalf("expected first promote to succeed: ok=%v err=%v", ok, err)
	}
	// Second call must not promote anyone else.
	ok, err = st.PromoteFirstAdmin(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatalf("second promote should be no-op when an admin exists")
	}
}

func TestUpdateUserSession_PersistsRefresh(t *testing.T) {
	st := newTestStore(t)
	cleanUsers(t, st)
	ctx := context.Background()

	u, _ := st.UpsertUserByFeishu(ctx, FeishuIdentity{OpenID: "ou_d", Email: "d@x", DisplayName: "D"})
	exp := time.Now().Add(30 * 24 * time.Hour)
	if err := st.UpdateUserSession(ctx, u.ID, "D2", "https://a", []byte{1, 2, 3, 4}, exp); err != nil {
		t.Fatal(err)
	}
	reloaded, _ := st.GetUserByID(ctx, u.ID)
	if reloaded.DisplayName != "D2" || reloaded.AvatarURL != "https://a" {
		t.Fatalf("update didn't take: %+v", reloaded)
	}
	if len(reloaded.RefreshTokenEncrypted) != 4 {
		t.Fatalf("refresh token not persisted: %v", reloaded.RefreshTokenEncrypted)
	}
}
