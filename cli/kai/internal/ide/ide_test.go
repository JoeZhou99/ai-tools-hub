package ide

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withCwd runs fn with the working directory temporarily switched to dir,
// restoring it on return. Test helpers, not goroutine-safe.
func withCwd(t *testing.T, dir string, fn func()) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir %s: %v", dir, err)
	}
	defer func() {
		if err := os.Chdir(orig); err != nil {
			t.Fatalf("restore cwd: %v", err)
		}
	}()
	fn()
}

// withHome overrides HOME for the duration of fn so homeJoin resolves to a
// temp dir; tests must NOT pollute the real ~/.
func withHome(t *testing.T, dir string, fn func()) {
	t.Helper()
	orig := os.Getenv("HOME")
	if err := os.Setenv("HOME", dir); err != nil {
		t.Fatalf("setenv HOME: %v", err)
	}
	defer os.Setenv("HOME", orig)
	fn()
}

func makeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	// `.git` can be a directory (normal repo) or a file (worktree). We make
	// a directory here; gitRoot's Lstat handles both.
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	return root
}

func TestGitRoot_FindsAncestor(t *testing.T) {
	root := makeRepo(t)
	sub := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	withCwd(t, sub, func() {
		got, err := gitRoot()
		if err != nil {
			t.Fatalf("gitRoot: %v", err)
		}
		// macOS resolves /var → /private/var; compare against the same Lstat-able form.
		wantReal, _ := filepath.EvalSymlinks(root)
		gotReal, _ := filepath.EvalSymlinks(got)
		if gotReal != wantReal {
			t.Fatalf("gitRoot = %q, want %q", gotReal, wantReal)
		}
	})
}

func TestGitRoot_NoRepoReturnsErr(t *testing.T) {
	// A bare temp dir with no .git anywhere up the tree from the test process'
	// real cwd would still find this repo's .git. So we chdir somewhere that
	// is *outside* the repo before probing.
	outside := t.TempDir()
	withCwd(t, outside, func() {
		_, err := gitRoot()
		if !errors.Is(err, ErrNoProject) {
			t.Fatalf("want ErrNoProject, got %v", err)
		}
	})
}

func TestClaude_UserScopePaths(t *testing.T) {
	home := t.TempDir()
	withHome(t, home, func() {
		a := &claudeAdapter{}
		mcp, err := a.MCPConfigPath(ScopeUser)
		if err != nil {
			t.Fatalf("mcp user: %v", err)
		}
		if want := filepath.Join(home, ".claude.json"); mcp != want {
			t.Errorf("MCP user = %q, want %q", mcp, want)
		}
		skill, sup, err := a.SkillRoot(ScopeUser)
		if err != nil {
			t.Fatalf("skill user: %v", err)
		}
		if want := filepath.Join(home, ".claude", "skills"); skill != want {
			t.Errorf("Skill user = %q, want %q", skill, want)
		}
		if sup != SupportNative {
			t.Errorf("Claude user skill support = %v, want SupportNative", sup)
		}
	})
}

func TestClaude_ProjectScopePaths(t *testing.T) {
	repo := makeRepo(t)
	withCwd(t, repo, func() {
		a := &claudeAdapter{}
		mcp, err := a.MCPConfigPath(ScopeProject)
		if err != nil {
			t.Fatalf("mcp project: %v", err)
		}
		// On macOS, repo paths may be under /var which symlinks to /private/var.
		if !strings.HasSuffix(mcp, ".mcp.json") {
			t.Errorf("MCP project = %q, want suffix .mcp.json", mcp)
		}
		skill, sup, err := a.SkillRoot(ScopeProject)
		if err != nil {
			t.Fatalf("skill project: %v", err)
		}
		if !strings.HasSuffix(skill, filepath.Join(".claude", "skills")) {
			t.Errorf("Skill project = %q, want suffix .claude/skills", skill)
		}
		if sup != SupportNative {
			t.Errorf("Claude project skill support = %v, want SupportNative", sup)
		}
	})
}

func TestCursor_NoFabricatedSkillsCursorPath(t *testing.T) {
	home := t.TempDir()
	withHome(t, home, func() {
		a := &cursorAdapter{}
		skill, sup, err := a.SkillRoot(ScopeUser)
		if err != nil {
			t.Fatalf("cursor skill: %v", err)
		}
		// Regression: earlier versions used ~/.cursor/skills-cursor/ which is
		// not in cursor.com/docs/skills. The current path is ~/.cursor/skills/.
		if strings.Contains(skill, "skills-cursor") {
			t.Errorf("Cursor skill path = %q still contains fabricated 'skills-cursor'", skill)
		}
		if want := filepath.Join(home, ".cursor", "skills"); skill != want {
			t.Errorf("Cursor user skill = %q, want %q", skill, want)
		}
		if sup != SupportNative {
			t.Errorf("Cursor user skill support = %v, want SupportNative", sup)
		}
	})
}

func TestCursor_ProjectMCPPath(t *testing.T) {
	repo := makeRepo(t)
	withCwd(t, repo, func() {
		a := &cursorAdapter{}
		p, err := a.MCPConfigPath(ScopeProject)
		if err != nil {
			t.Fatalf("cursor project mcp: %v", err)
		}
		if !strings.HasSuffix(p, filepath.Join(".cursor", "mcp.json")) {
			t.Errorf("Cursor project mcp = %q, want suffix .cursor/mcp.json", p)
		}
	})
}

// Codex has the only asymmetric Skill layout: user-scope is ~/.codex/skills/
// (per developers.openai.com/codex/skills) but project-scope is
// <repo>/.agents/skills/ (the vendor-neutral path Codex scans bottom-up).
// Both scopes are still SupportExperimental as of 2026-05.
func TestCodex_AsymmetricSkillPaths(t *testing.T) {
	home := t.TempDir()
	repo := makeRepo(t)
	withHome(t, home, func() {
		withCwd(t, repo, func() {
			a := &codexAdapter{}

			userSkill, userSup, err := a.SkillRoot(ScopeUser)
			if err != nil {
				t.Fatalf("codex user skill: %v", err)
			}
			if want := filepath.Join(home, ".codex", "skills"); userSkill != want {
				t.Errorf("Codex user skill = %q, want %q", userSkill, want)
			}
			if userSup != SupportExperimental {
				t.Errorf("Codex user skill support = %v, want SupportExperimental", userSup)
			}

			projSkill, projSup, err := a.SkillRoot(ScopeProject)
			if err != nil {
				t.Fatalf("codex project skill: %v", err)
			}
			if !strings.HasSuffix(projSkill, filepath.Join(".agents", "skills")) {
				t.Errorf("Codex project skill = %q, want suffix .agents/skills", projSkill)
			}
			// The project skill path must NOT be .codex/skills — that's where
			// Codex puts user-scope skills, not repo-scope. Catching the swap
			// here protects us from a class of off-by-one mistakes.
			if strings.HasSuffix(projSkill, filepath.Join(".codex", "skills")) {
				t.Errorf("Codex project skill should not be under .codex/skills; got %q", projSkill)
			}
			if projSup != SupportExperimental {
				t.Errorf("Codex project skill support = %v, want SupportExperimental", projSup)
			}

			// MCP is symmetric: .codex/config.toml in both scopes.
			projMCP, err := a.MCPConfigPath(ScopeProject)
			if err != nil {
				t.Fatalf("codex project mcp: %v", err)
			}
			if !strings.HasSuffix(projMCP, filepath.Join(".codex", "config.toml")) {
				t.Errorf("Codex project MCP = %q, want suffix .codex/config.toml", projMCP)
			}
		})
	})
}

func TestProjectScope_OutsideRepoReturnsErrNoProject(t *testing.T) {
	outside := t.TempDir()
	withCwd(t, outside, func() {
		a := &claudeAdapter{}
		if _, err := a.MCPConfigPath(ScopeProject); !errors.Is(err, ErrNoProject) {
			t.Fatalf("MCPConfigPath: want ErrNoProject, got %v", err)
		}
		if _, _, err := a.SkillRoot(ScopeProject); !errors.Is(err, ErrNoProject) {
			t.Fatalf("SkillRoot: want ErrNoProject, got %v", err)
		}
	})
}
