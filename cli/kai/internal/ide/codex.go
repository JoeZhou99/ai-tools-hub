package ide

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"

	"github.com/org/ai-tools-hub/cli/kai/internal/merge"
)

type codexAdapter struct{}

func (a *codexAdapter) Kind() Kind { return KindCodex }

func (a *codexAdapter) Detect() bool {
	dir, err := homeJoin(".codex")
	if err != nil {
		return false
	}
	_, err = lstat(dir)
	return err == nil
}

// Preflight enforces the Codex 0.23.0 minimum for project-scope writes.
// User-scope writes are unaffected (the CVE is specific to `.env` +
// CODEX_HOME redirection in repository contexts). If `codex` is not on PATH
// we cannot verify, so we allow the write — refusing on missing binary would
// break first-time users who install Codex after kai.
func (a *codexAdapter) Preflight(scope Scope) error {
	if scope != ScopeProject {
		return nil
	}
	v, err := codexInstalledVersion()
	if err != nil {
		// `codex` not installed (or not on PATH) — we cannot enforce. Let
		// the write proceed; the user will discover Codex isn't there when
		// they try to use it.
		return nil
	}
	if v.lt(minCodexVersionForProjectScope) {
		return fmt.Errorf("%w (installed: %s, required: >= %s)",
			ErrCodexVersionTooOld, v, minCodexVersionForProjectScope)
	}
	return nil
}

func (a *codexAdapter) MCPConfigPath(scope Scope) (string, error) {
	switch scope {
	case ScopeProject:
		return projectJoin(".codex", "config.toml")
	default:
		return homeJoin(".codex", "config.toml")
	}
}

// SkillRoot — per developers.openai.com/codex/skills the user-scope path is
// $CODEX_HOME/skills (default ~/.codex/skills), and the project-scope path is
// .agents/skills, scanned in every directory from cwd up to the repo root.
// Both scopes are gated by `codex --enable skills` as of 2026-05 (still
// experimental), which is what SupportExperimental signals to `kai doctor`.
func (a *codexAdapter) SkillRoot(scope Scope) (string, SkillSupport, error) {
	switch scope {
	case ScopeProject:
		p, err := projectJoin(".agents", "skills")
		return p, SupportExperimental, err
	default:
		p, err := homeJoin(".codex", "skills")
		return p, SupportExperimental, err
	}
}

func (a *codexAdapter) SetServer(scope Scope, name string, spec ServerSpec) error {
	path, err := a.MCPConfigPath(scope)
	if err != nil {
		return err
	}
	f, err := merge.LoadCodex(path)
	if err != nil {
		return err
	}
	entry := merge.CodexEntry{
		"command":    spec.Command,
		"kai_source": spec.Source,
	}
	if len(spec.Args) > 0 {
		entry["args"] = spec.Args
	}
	if len(spec.Env) > 0 {
		entry["env"] = spec.Env
	}
	if err := f.Set(name, entry); err != nil {
		return err
	}
	return f.Save(path)
}

func (a *codexAdapter) RemoveServer(scope Scope, name string) (bool, error) {
	path, err := a.MCPConfigPath(scope)
	if err != nil {
		return false, err
	}
	f, err := merge.LoadCodex(path)
	if err != nil {
		return false, err
	}
	removed := f.Remove(name)
	if removed {
		if err := f.Save(path); err != nil {
			return false, err
		}
	}
	return removed, nil
}

func (a *codexAdapter) ListManaged(scope Scope) ([]string, error) {
	path, err := a.MCPConfigPath(scope)
	if err != nil {
		return nil, err
	}
	f, err := merge.LoadCodex(path)
	if err != nil {
		return nil, err
	}
	return f.ManagedNames(), nil
}

// CodexSkillsFlag describes what we learned about the user's persisted
// skills-feature setting in ~/.codex/config.toml.
type CodexSkillsFlag int

const (
	// CodexSkillsUnknown — we couldn't read or parse the config; treat as
	// "no information" rather than enabled/disabled.
	CodexSkillsUnknown CodexSkillsFlag = iota
	// CodexSkillsDefaultEnabled — no explicit `[features].skills` key. Per
	// the `codex features list` default, skills loads.
	CodexSkillsDefaultEnabled
	// CodexSkillsExplicitlyEnabled — `[features].skills = true`.
	CodexSkillsExplicitlyEnabled
	// CodexSkillsExplicitlyDisabled — `[features].skills = false`. SKILL.md
	// files kai writes will not load until the user re-enables it.
	CodexSkillsExplicitlyDisabled
)

// ReadCodexSkillsFlag reads ~/.codex/config.toml and reports the user's
// persisted `[features].skills` state. It is a doctor-only helper, not part
// of the Adapter interface, because no other client today has an equivalent.
//
// A missing config file is reported as CodexSkillsDefaultEnabled (the same
// behavior `codex features list` would show on a fresh install). Any read or
// parse error returns CodexSkillsUnknown so doctor degrades gracefully
// instead of failing the whole report.
func ReadCodexSkillsFlag() CodexSkillsFlag {
	path, err := homeJoin(".codex", "config.toml")
	if err != nil {
		return CodexSkillsUnknown
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return CodexSkillsDefaultEnabled
		}
		return CodexSkillsUnknown
	}
	var doc struct {
		Features map[string]any `toml:"features"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		return CodexSkillsUnknown
	}
	v, present := doc.Features["skills"]
	if !present {
		return CodexSkillsDefaultEnabled
	}
	b, ok := v.(bool)
	if !ok {
		return CodexSkillsUnknown
	}
	if b {
		return CodexSkillsExplicitlyEnabled
	}
	return CodexSkillsExplicitlyDisabled
}
