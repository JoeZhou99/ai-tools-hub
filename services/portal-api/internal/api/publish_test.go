package api

import (
	"testing"

	"github.com/org/ai-tools-hub/services/portal-api/internal/store"
)

func strPtr(s string) *string { return &s }

func TestDerefStr(t *testing.T) {
	if got := derefStr(nil); got != "" {
		t.Errorf("nil -> %q, want empty", got)
	}
	if got := derefStr(strPtr("x")); got != "x" {
		t.Errorf("ptr(x) -> %q, want x", got)
	}
}

func TestApprovalMatchesPublish(t *testing.T) {
	approved := &store.Approval{
		FormKind:      strPtr("mcp"),
		FormNamespace: strPtr("team"),
		FormName:      strPtr("foo"),
		FormVersion:   strPtr("1.0.0"),
	}
	cases := []struct {
		name             string
		k, ns, n, semver string
		want             bool
	}{
		{"exact match", "mcp", "team", "foo", "1.0.0", true},
		{"wrong kind", "skill", "team", "foo", "1.0.0", false},
		{"wrong namespace", "mcp", "other", "foo", "1.0.0", false},
		{"wrong name", "mcp", "team", "bar", "1.0.0", false},
		{"wrong version", "mcp", "team", "foo", "1.0.1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := approvalMatchesPublish(approved, tc.k, tc.ns, tc.n, tc.semver)
			if got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestApprovalMatchesPublish_NilFields(t *testing.T) {
	// Legacy webhook-era approval rows (no form_* set) must never match a
	// pull-flow publish attempt, otherwise we'd silently consume the wrong
	// row. derefStr returns "" for nil, kind="" never matches a real kind.
	legacy := &store.Approval{}
	if approvalMatchesPublish(legacy, "mcp", "team", "foo", "1.0.0") {
		t.Fatal("legacy approval (nil form fields) matched a publish — would corrupt webhook-era rows")
	}
}
