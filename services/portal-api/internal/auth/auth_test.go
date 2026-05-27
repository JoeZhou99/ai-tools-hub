package auth

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/org/ai-tools-hub/services/portal-api/internal/store"
)

type fakeFeishu struct {
	exchanges []*FeishuUser
	refreshes []*FeishuUser
	idx       int
	refreshIn func(refresh string) (*FeishuUser, error)
}

func (f *fakeFeishu) AuthorizeURL(redirectURI, state string) string {
	return "https://feishu/authorize?state=" + state
}

func (f *fakeFeishu) ExchangeCodeForUser(_ context.Context, _, _ string) (*FeishuUser, error) {
	if f.idx >= len(f.exchanges) {
		return nil, errors.New("no more fake exchanges")
	}
	u := f.exchanges[f.idx]
	f.idx++
	return u, nil
}

func (f *fakeFeishu) RefreshUserToken(_ context.Context, refresh string) (*FeishuUser, error) {
	if f.refreshIn != nil {
		return f.refreshIn(refresh)
	}
	if len(f.refreshes) == 0 {
		return nil, errors.New("no fake refresh available")
	}
	r := f.refreshes[0]
	f.refreshes = f.refreshes[1:]
	return r, nil
}

func newTestService(t *testing.T) (*Service, *store.Store, *fakeFeishu) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:55434/ai_tools_hub?sslmode=disable"
	}
	st, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Use the test-only helper exported below to wipe state. Direct sql
	// access from another package would require exposing the pool, which
	// has no other use.
	store.TruncateForTest(t, st)
	t.Cleanup(func() { st.Close() })

	fake := &fakeFeishu{}
	svc, err := New(Config{
		Mode:              ModeFeishu,
		SessionSecret:     []byte("test-session-secret-please-rotate"),
		FeishuRedirectURI: "http://localhost:3000/cb",
		FeishuOAuthClient: fake,
	}, st)
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, fake
}

func TestFeishuLoginPersistsEncryptedRefreshToken(t *testing.T) {
	svc, st, fake := newTestService(t)
	ctx := context.Background()

	plainRefresh := "ur-real-feishu-refresh-token-very-secret"
	fake.exchanges = []*FeishuUser{{
		OpenID:           "ou_alice",
		UnionID:          "on_alice",
		Email:            "alice@corp.com",
		Name:             "Alice",
		AvatarURL:        "https://cdn/a",
		AccessToken:      "at-1",
		RefreshToken:     plainRefresh,
		ExpiresIn:        7200,
		RefreshExpiresIn: 30 * 24 * 3600,
	}}

	tok, u, err := svc.FeishuLogin(ctx, "code-1")
	if err != nil {
		t.Fatalf("FeishuLogin: %v", err)
	}
	if tok.AccessToken == "" || u.ID == "" {
		t.Fatalf("missing token/user: %+v %+v", tok, u)
	}
	// First user must be promoted to admin via PromoteFirstAdmin.
	if !u.IsAdmin {
		t.Fatalf("first user should be promoted to admin")
	}

	// The stored refresh token must be encrypted (not equal to plaintext)
	// and must unseal cleanly via the service's cipher.
	reloaded, err := st.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(reloaded.RefreshTokenEncrypted) == plainRefresh {
		t.Fatalf("refresh token stored in plaintext")
	}
	got, err := svc.cipher.Open(reloaded.RefreshTokenEncrypted)
	if err != nil {
		t.Fatalf("cipher.Open: %v", err)
	}
	if string(got) != plainRefresh {
		t.Fatalf("roundtrip mismatch: got %q want %q", string(got), plainRefresh)
	}
}

func TestFeishuRefreshRotatesToken(t *testing.T) {
	svc, st, fake := newTestService(t)
	ctx := context.Background()

	fake.exchanges = []*FeishuUser{{
		OpenID:           "ou_bob",
		Email:            "bob@corp.com",
		Name:             "Bob",
		AccessToken:      "at-1",
		RefreshToken:     "rt-1",
		RefreshExpiresIn: 30 * 24 * 3600,
	}}
	_, u, err := svc.FeishuLogin(ctx, "code-1")
	if err != nil {
		t.Fatal(err)
	}

	// Record the sealed material before refresh.
	before, _ := st.GetUserByID(ctx, u.ID)
	if len(before.RefreshTokenEncrypted) == 0 {
		t.Fatalf("no refresh token after login")
	}

	// Refresh: server returns a rotated refresh_token.
	fake.refreshIn = func(rt string) (*FeishuUser, error) {
		if rt != "rt-1" {
			return nil, errors.New("wrong refresh token presented: " + rt)
		}
		return &FeishuUser{
			OpenID:           "ou_bob",
			Email:            "bob@corp.com",
			Name:             "Bob 2",
			AccessToken:      "at-2",
			RefreshToken:     "rt-2",
			RefreshExpiresIn: 30 * 24 * 3600,
		}, nil
	}
	_, _, err = svc.FeishuRefresh(ctx, u.ID)
	if err != nil {
		t.Fatalf("FeishuRefresh: %v", err)
	}

	after, _ := st.GetUserByID(ctx, u.ID)
	if string(after.RefreshTokenEncrypted) == string(before.RefreshTokenEncrypted) {
		t.Fatalf("refresh token did not rotate in DB")
	}
	got, _ := svc.cipher.Open(after.RefreshTokenEncrypted)
	if string(got) != "rt-2" {
		t.Fatalf("expected rotated refresh rt-2, got %q", got)
	}
	if after.DisplayName != "Bob 2" {
		t.Fatalf("display name didn't refresh: %q", after.DisplayName)
	}
}

func TestSubsequentFeishuLoginsAreNotAllAdmins(t *testing.T) {
	svc, _, fake := newTestService(t)
	ctx := context.Background()

	fake.exchanges = []*FeishuUser{
		{OpenID: "ou_first", Email: "a@x", Name: "A", AccessToken: "at", RefreshToken: "r1"},
		{OpenID: "ou_second", Email: "b@x", Name: "B", AccessToken: "at", RefreshToken: "r2"},
	}
	_, first, err := svc.FeishuLogin(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if !first.IsAdmin {
		t.Fatalf("first user must be admin")
	}
	_, second, err := svc.FeishuLogin(ctx, "c2")
	if err != nil {
		t.Fatal(err)
	}
	if second.IsAdmin {
		t.Fatalf("second user must NOT be auto-admin")
	}
}
