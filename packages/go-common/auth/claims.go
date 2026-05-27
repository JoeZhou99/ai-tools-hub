// Package auth defines the platform-wide claim shape extracted from the IdP's
// id_token / access_token. We extract a fixed, minimal projection so handlers
// don't accidentally couple to vendor-specific JWT layouts.
package auth

import (
	"context"
	"strings"
)

// Subject is the canonical identity attached to a request. It survives across
// process boundaries via headers (X-Forwarded-User-*) when the gateway
// terminates auth.
type Subject struct {
	UserID  string   // stable opaque id, e.g. "u_4123"
	Email   string   // primary email
	Name    string   // display name
	Teams   []string // group / team memberships
	IsAdmin bool     // tenant admin
	Scopes  []string // OAuth scopes
}

// HasTeam returns true if the subject is a member of the given team.
func (s *Subject) HasTeam(team string) bool {
	for _, t := range s.Teams {
		if strings.EqualFold(t, team) {
			return true
		}
	}
	return false
}

type ctxKey struct{}

func WithSubject(ctx context.Context, s *Subject) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

func FromContext(ctx context.Context) (*Subject, bool) {
	s, ok := ctx.Value(ctxKey{}).(*Subject)
	return s, ok
}

// MustFromContext panics if no subject is attached. Use only inside handlers
// guarded by an auth middleware that always populates it.
func MustFromContext(ctx context.Context) *Subject {
	s, ok := FromContext(ctx)
	if !ok {
		panic("auth: no subject in context (missing middleware?)")
	}
	return s
}
