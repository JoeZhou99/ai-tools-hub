package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/org/ai-tools-hub/cli/kai/internal/ide"
	"github.com/org/ai-tools-hub/cli/kai/internal/skill"
)

// fakeAdapter is a minimal ide.Adapter for drift tests. Only SkillRoot and
// Kind are exercised by computeDrift; the rest panic if anything tries to
// call them so a future refactor doesn't silently grow the surface.
type fakeAdapter struct {
	kind      ide.Kind
	root      string
	support   ide.SkillSupport
	rootErr   error
	noProject bool
}

func (f *fakeAdapter) Kind() ide.Kind { return f.kind }
func (f *fakeAdapter) Detect() bool   { return true }
func (f *fakeAdapter) Preflight(ide.Scope) error {
	return nil
}
func (f *fakeAdapter) MCPConfigPath(ide.Scope) (string, error) { panic("unused") }
func (f *fakeAdapter) SetServer(ide.Scope, string, ide.ServerSpec) error {
	panic("unused")
}
func (f *fakeAdapter) RemoveServer(ide.Scope, string) (bool, error) { panic("unused") }
func (f *fakeAdapter) ListManaged(ide.Scope) ([]string, error)      { panic("unused") }
func (f *fakeAdapter) SkillRoot(ide.Scope) (string, ide.SkillSupport, error) {
	if f.noProject {
		return "", ide.SupportNative, ide.ErrNoProject
	}
	if f.rootErr != nil {
		return "", ide.SupportNone, f.rootErr
	}
	return f.root, f.support, nil
}

func writeMarker(t *testing.T, root, ns, name, semver, sha string) {
	t.Helper()
	// Skill leaves are flat (`<root>/<ns>-<name>/`) — see skill.leafName.
	// Keep this helper in lockstep with the production layout so doctor's
	// drift logic walks the same paths in tests as it does in prod.
	leaf := filepath.Join(root, ns+"-"+name)
	if err := os.MkdirAll(leaf, 0o755); err != nil {
		t.Fatalf("mkdir leaf: %v", err)
	}
	m := skill.Marker{
		Source:      "registry/skill/" + ns + "/" + name + "@" + semver,
		Kind:        "skill",
		Namespace:   ns,
		Name:        name,
		Semver:      semver,
		ArtifactSHA: sha,
		InstalledAt: time.Now(),
		ManagedBy:   "kai",
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal marker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(leaf, skill.ManagedMarker), b, 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}
}

func TestComputeDrift_SameSHA_NoDrift(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	writeMarker(t, a, "ns", "x", "1.0.0", "deadbeef")
	writeMarker(t, b, "ns", "x", "1.0.0", "deadbeef")

	entries, total, _, errs := computeDrift([]ide.Adapter{
		&fakeAdapter{kind: ide.KindClaude, root: a, support: ide.SupportNative},
		&fakeAdapter{kind: ide.KindCursor, root: b, support: ide.SupportNative},
	}, ide.ScopeProject)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if total != 2 {
		t.Errorf("total = %d, want 2", total)
	}
	if len(entries) != 0 {
		t.Errorf("expected no drift, got %d entries: %+v", len(entries), entries)
	}
}

func TestComputeDrift_DifferentSHA_Drift(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	writeMarker(t, a, "ns", "x", "1.0.0", "aaaa")
	writeMarker(t, b, "ns", "x", "1.0.0", "bbbb")

	entries, _, _, errs := computeDrift([]ide.Adapter{
		&fakeAdapter{kind: ide.KindClaude, root: a, support: ide.SupportNative},
		&fakeAdapter{kind: ide.KindCursor, root: b, support: ide.SupportNative},
	}, ide.ScopeProject)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(entries) != 1 {
		t.Fatalf("want 1 drift entry, got %d", len(entries))
	}
	if entries[0].ref != "ns/x" {
		t.Errorf("ref = %q, want ns/x", entries[0].ref)
	}
	if len(entries[0].instances) != 2 {
		t.Errorf("want 2 instances, got %d", len(entries[0].instances))
	}
	// Instances must be ordered by Kind for deterministic doctor output.
	if entries[0].instances[0].kind > entries[0].instances[1].kind {
		t.Errorf("instances not sorted by kind: %+v", entries[0].instances)
	}
}

func TestComputeDrift_SkillOnlyInOneClient_NotDrift(t *testing.T) {
	// A skill installed in only one client is not drift — it's just a subset
	// install. Most users won't subscribe every skill to every IDE.
	a := t.TempDir()
	b := t.TempDir()
	writeMarker(t, a, "ns", "x", "1.0.0", "aaaa")
	// b has no skills.

	entries, total, _, _ := computeDrift([]ide.Adapter{
		&fakeAdapter{kind: ide.KindClaude, root: a, support: ide.SupportNative},
		&fakeAdapter{kind: ide.KindCursor, root: b, support: ide.SupportNative},
	}, ide.ScopeProject)
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(entries) != 0 {
		t.Errorf("expected no drift, got %+v", entries)
	}
}

func TestComputeDrift_ThreeClientsOneDiverges(t *testing.T) {
	// The realistic case: Claude + Cursor were installed in the same kai
	// command, then the user hand-edited Codex's copy to test something.
	a := t.TempDir()
	b := t.TempDir()
	c := t.TempDir()
	writeMarker(t, a, "ns", "x", "1.0.0", "deadbeef")
	writeMarker(t, b, "ns", "x", "1.0.0", "deadbeef")
	writeMarker(t, c, "ns", "x", "1.0.0", "hand-edit")

	entries, _, _, _ := computeDrift([]ide.Adapter{
		&fakeAdapter{kind: ide.KindClaude, root: a, support: ide.SupportNative},
		&fakeAdapter{kind: ide.KindCursor, root: b, support: ide.SupportNative},
		&fakeAdapter{kind: ide.KindCodex, root: c, support: ide.SupportExperimental},
	}, ide.ScopeProject)
	if len(entries) != 1 {
		t.Fatalf("want 1 drift entry, got %d", len(entries))
	}
	if len(entries[0].instances) != 3 {
		t.Errorf("want 3 instances in drift entry, got %d", len(entries[0].instances))
	}
}

func TestComputeDrift_NoProjectPropagates(t *testing.T) {
	// When every adapter says "no git repo" we must surface noProject so the
	// caller can print a single tidy line instead of three skill-root errors.
	_, _, noProject, errs := computeDrift([]ide.Adapter{
		&fakeAdapter{kind: ide.KindClaude, noProject: true},
		&fakeAdapter{kind: ide.KindCursor, noProject: true},
	}, ide.ScopeProject)
	if !noProject {
		t.Error("expected noProject=true")
	}
	if len(errs) != 0 {
		t.Errorf("expected no ioErrs when only noProject, got %v", errs)
	}
}

func TestComputeDrift_UnsupportedScopeSkipped(t *testing.T) {
	// SupportNone adapters contribute nothing — they don't error, they don't
	// show up as drift candidates, they're simply absent.
	a := t.TempDir()
	writeMarker(t, a, "ns", "x", "1.0.0", "aaaa")

	entries, total, _, errs := computeDrift([]ide.Adapter{
		&fakeAdapter{kind: ide.KindClaude, root: a, support: ide.SupportNative},
		&fakeAdapter{kind: ide.KindCursor, root: "/nonexistent", support: ide.SupportNone},
	}, ide.ScopeUser)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(entries) != 0 {
		t.Errorf("expected no drift, got %+v", entries)
	}
}

func TestShortSHA(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", "(no sha)"},
		{"abc", "abc"},
		{"0123456789abcdef0123", "0123456789ab"},
	}
	for _, tc := range cases {
		if got := shortSHA(tc.in); got != tc.want {
			t.Errorf("shortSHA(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestReadMarker_RoundTrip sanity-checks that skill.ReadMarker (used by
// computeDrift) interoperates with whatever Install writes. We don't go
// through Install here, but the marker shape it produces is the same one
// writeMarker emits in these tests; if that contract drifts, doctor stops
// working.
func TestReadMarker_RoundTrip(t *testing.T) {
	root := t.TempDir()
	writeMarker(t, root, "ns", "x", "1.0.0", "deadbeef")
	m, err := skill.ReadMarker(filepath.Join(root, "ns-x"))
	if err != nil {
		t.Fatalf("ReadMarker: %v", err)
	}
	if m.ArtifactSHA != "deadbeef" || m.Semver != "1.0.0" {
		t.Errorf("marker round-trip lost data: %+v", m)
	}
	if !strings.HasPrefix(m.Source, "registry/skill/ns/x@") {
		t.Errorf("marker source mangled: %q", m.Source)
	}
}
