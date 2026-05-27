// Package ide is the adapter layer that lets kai read & write IDE
// configuration files without touching user-authored entries.
package ide

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Kind identifies a target IDE.
type Kind string

const (
	KindCursor Kind = "cursor"
	KindCodex  Kind = "codex"
	KindClaude Kind = "claude"
)

// All returns the kinds the CLI knows about today.
func All() []Kind { return []Kind{KindCursor, KindCodex, KindClaude} }

// Scope selects whether an install targets the current user's home directory
// (shared across all the user's projects, machine-private) or the current git
// repository (in-tree, shared with the team via git). See ADR-0011.
type Scope string

const (
	ScopeUser    Scope = "user"
	ScopeProject Scope = "project"
)

// SkillSupport classifies how a target client loads SKILL.md at a given scope.
// kai uses it so `doctor` can speak truthfully about whether an install will
// actually be picked up.
type SkillSupport int

const (
	// SupportNative — the client loads SKILL.md from this directory directly.
	SupportNative SkillSupport = iota
	// SupportExperimental — the client supports SKILL.md here, but the feature
	// is opt-in (e.g. Codex `--enable skills`). kai writes the files; the user
	// still has to enable the flag on the client side.
	SupportExperimental
	// SupportNone — the client has no Skill mechanism at this scope.
	SupportNone
)

// ErrNoProject is returned by adapters when ScopeProject is requested but the
// caller is not inside a git repository.
var ErrNoProject = errors.New("not inside a git repository (use --scope user or cd into a repo)")

// ErrCodexVersionTooOld is returned by codexAdapter.Preflight when the
// installed `codex` binary predates 0.23.0 — the release that fixed the
// .env + CODEX_HOME silent-redirect CVE (Check Point Research, 2025-08).
// Writing project-scope MCP config to an older Codex exposes the user to
// command execution from untrusted repositories. CLI surfaces this as a
// "use --force to override" condition.
var ErrCodexVersionTooOld = errors.New("codex < 0.23.0 has a known CVE for project-scope config; upgrade or pass --force")

// Adapter is the unified surface every IDE implements. M1 ships Cursor, Codex,
// and Claude Code; future IDEs can be added without touching callers.
type Adapter interface {
	Kind() Kind
	// Detect whether this IDE looks installed on the current machine.
	Detect() bool
	// Preflight checks any client-side precondition that must hold before we
	// write at the given scope. Returning a non-nil error blocks writes;
	// callers may treat known sentinel errors (e.g. ErrCodexVersionTooOld) as
	// recoverable via --force.
	Preflight(scope Scope) error
	// MCPConfigPath returns the absolute path of the MCP config file kai will
	// modify for the given scope. ScopeProject returns ErrNoProject when cwd
	// is not in a git repo.
	MCPConfigPath(scope Scope) (string, error)
	// SetServer registers (or updates) a managed MCP server entry.
	SetServer(scope Scope, name string, entry ServerSpec) error
	// RemoveServer deletes a managed entry; no-op for non-managed entries.
	RemoveServer(scope Scope, name string) (bool, error)
	// ListManaged returns names currently owned by kai at the given scope.
	ListManaged(scope Scope) ([]string, error)

	// SkillRoot returns the absolute directory under which kai materializes
	// Skill bundles for the given scope, plus how the client loads them. A
	// SupportNone return means the caller should skip Skills on this IDE at
	// this scope (an empty path is also returned in that case).
	SkillRoot(scope Scope) (string, SkillSupport, error)
}

// ServerSpec is the IDE-agnostic server description kai computes from
// the registry's manifest. Each adapter projects these fields onto its own
// config syntax.
type ServerSpec struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	// Source records where the entry came from — "registry/<kind>/<ns>/<name>@<ver>".
	// IDE adapters embed this so `kai doctor` can verify drift.
	Source string `json:"source,omitempty"`
}

// AdaptersFor returns one adapter per detected IDE; pass `kinds` empty to
// request all of them.
func AdaptersFor(kinds []Kind) []Adapter {
	want := map[Kind]bool{}
	if len(kinds) == 0 {
		for _, k := range All() {
			want[k] = true
		}
	} else {
		for _, k := range kinds {
			want[k] = true
		}
	}
	out := make([]Adapter, 0, len(want))
	if want[KindCursor] {
		out = append(out, &cursorAdapter{})
	}
	if want[KindCodex] {
		out = append(out, &codexAdapter{})
	}
	if want[KindClaude] {
		out = append(out, &claudeAdapter{})
	}
	return out
}

// homeJoin joins under the user's home dir with a clear error message.
func homeJoin(parts ...string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("homedir: %w", err)
	}
	return filepath.Join(append([]string{home}, parts...)...), nil
}

// projectJoin joins under the current git repository root with a clear error
// when cwd is not in a repo. The adapter is responsible for declaring the
// relative vendor path; this helper just resolves <repo>.
func projectJoin(parts ...string) (string, error) {
	root, err := gitRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{root}, parts...)...), nil
}
