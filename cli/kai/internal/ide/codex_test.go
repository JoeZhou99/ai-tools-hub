package ide

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseSemver(t *testing.T) {
	cases := []struct {
		in        string
		want      semver
		wantError bool
	}{
		{"codex-cli 0.27.1", semver{0, 27, 1}, false},
		{"0.23.0", semver{0, 23, 0}, false},
		{"1.10.42-rc.1+build", semver{1, 10, 42}, false},
		{"v2.0.0", semver{2, 0, 0}, false},
		{"no-version-here", semver{}, true},
		{"", semver{}, true},
	}
	for _, tc := range cases {
		got, err := parseSemver(tc.in)
		if tc.wantError {
			if err == nil {
				t.Errorf("parseSemver(%q) = %v, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseSemver(%q) errored: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseSemver(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestSemverLt(t *testing.T) {
	cases := []struct {
		a, b semver
		want bool
	}{
		{semver{0, 22, 99}, semver{0, 23, 0}, true},
		{semver{0, 23, 0}, semver{0, 23, 0}, false},
		{semver{0, 23, 1}, semver{0, 23, 0}, false},
		{semver{1, 0, 0}, semver{0, 99, 99}, false},
		{semver{0, 99, 99}, semver{1, 0, 0}, true},
	}
	for _, tc := range cases {
		if got := tc.a.lt(tc.b); got != tc.want {
			t.Errorf("%v.lt(%v) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// withCodexVersion patches the codexVersionFromCmd seam to return a fixed
// output, simulating the result of `codex --version` without actually running
// codex. Tests must defer-restore the previous value.
func withCodexVersion(t *testing.T, output string, err error, fn func()) {
	t.Helper()
	orig := codexVersionFromCmd
	codexVersionFromCmd = func() (string, error) { return output, err }
	defer func() { codexVersionFromCmd = orig }()
	fn()
}

func TestCodex_Preflight_UserScope_NoCheck(t *testing.T) {
	// User scope shouldn't run the version check at all — even a clearly old
	// version must not block, because the CVE is project-scope specific.
	withCodexVersion(t, "codex-cli 0.10.0", nil, func() {
		a := &codexAdapter{}
		if err := a.Preflight(ScopeUser); err != nil {
			t.Errorf("user-scope preflight should be no-op, got %v", err)
		}
	})
}

func TestCodex_Preflight_ProjectScope_TooOld(t *testing.T) {
	withCodexVersion(t, "codex-cli 0.22.5", nil, func() {
		a := &codexAdapter{}
		err := a.Preflight(ScopeProject)
		if !errors.Is(err, ErrCodexVersionTooOld) {
			t.Errorf("preflight should reject 0.22.5 with ErrCodexVersionTooOld, got %v", err)
		}
	})
}

func TestCodex_Preflight_ProjectScope_Ok(t *testing.T) {
	cases := []string{
		"codex-cli 0.23.0",
		"codex-cli 0.23.1",
		"codex-cli 1.0.0",
	}
	for _, out := range cases {
		withCodexVersion(t, out, nil, func() {
			a := &codexAdapter{}
			if err := a.Preflight(ScopeProject); err != nil {
				t.Errorf("preflight(%q) = %v, want nil", out, err)
			}
		})
	}
}

func TestCodex_Preflight_MissingBinary_Allowed(t *testing.T) {
	// We deliberately do NOT block when codex isn't installed: refusing on a
	// missing binary would break the workflow of "install codex AFTER kai".
	withCodexVersion(t, "", errors.New("codex: command not found"), func() {
		a := &codexAdapter{}
		if err := a.Preflight(ScopeProject); err != nil {
			t.Errorf("missing codex should not block; got %v", err)
		}
	})
}

func TestReadCodexSkillsFlag(t *testing.T) {
	cases := []struct {
		name    string
		content string
		write   bool
		want    CodexSkillsFlag
	}{
		{
			name:  "missing config file → default enabled",
			write: false,
			want:  CodexSkillsDefaultEnabled,
		},
		{
			name:    "no features table → default enabled",
			content: "model = \"o4-mini\"\n",
			write:   true,
			want:    CodexSkillsDefaultEnabled,
		},
		{
			name:    "features table without skills key → default enabled",
			content: "[features]\nunified_exec = true\n",
			write:   true,
			want:    CodexSkillsDefaultEnabled,
		},
		{
			name:    "skills = true",
			content: "[features]\nskills = true\n",
			write:   true,
			want:    CodexSkillsExplicitlyEnabled,
		},
		{
			name:    "skills = false",
			content: "[features]\nskills = false\n",
			write:   true,
			want:    CodexSkillsExplicitlyDisabled,
		},
		{
			name:    "skills = not-a-bool → unknown",
			content: "[features]\nskills = \"yes\"\n",
			write:   true,
			want:    CodexSkillsUnknown,
		},
		{
			name:    "malformed toml → unknown",
			content: "[features\nskills = true",
			write:   true,
			want:    CodexSkillsUnknown,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if tc.write {
				if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(tc.content), 0o644); err != nil {
					t.Fatalf("write: %v", err)
				}
			}
			withHome(t, home, func() {
				if got := ReadCodexSkillsFlag(); got != tc.want {
					t.Errorf("ReadCodexSkillsFlag() = %v, want %v", got, tc.want)
				}
			})
		})
	}
}
