package ide

import (
	"github.com/org/ai-tools-hub/cli/kai/internal/merge"
)

type cursorAdapter struct{}

func (a *cursorAdapter) Kind() Kind { return KindCursor }

func (a *cursorAdapter) Detect() bool {
	// Cursor is detected by the presence of ~/.cursor/, which the app
	// creates on first launch. We don't require the binary to be on PATH.
	dir, err := homeJoin(".cursor")
	if err != nil {
		return false
	}
	_, err = lstat(dir)
	return err == nil
}

func (a *cursorAdapter) Preflight(Scope) error { return nil }

func (a *cursorAdapter) MCPConfigPath(scope Scope) (string, error) {
	switch scope {
	case ScopeProject:
		return projectJoin(".cursor", "mcp.json")
	default:
		return homeJoin(".cursor", "mcp.json")
	}
}

// SkillRoot — Cursor reads SKILL.md from <scope>/.cursor/skills/. Per
// cursor.com/docs/skills it also reads the vendor-neutral .agents/skills/,
// but we write the native path so `kai doctor` can speak unambiguously about
// which client loaded what (see ADR-0011, Alternative C).
func (a *cursorAdapter) SkillRoot(scope Scope) (string, SkillSupport, error) {
	switch scope {
	case ScopeProject:
		p, err := projectJoin(".cursor", "skills")
		return p, SupportNative, err
	default:
		p, err := homeJoin(".cursor", "skills")
		return p, SupportNative, err
	}
}

func (a *cursorAdapter) SetServer(scope Scope, name string, spec ServerSpec) error {
	path, err := a.MCPConfigPath(scope)
	if err != nil {
		return err
	}
	f, err := merge.LoadCursor(path)
	if err != nil {
		return err
	}
	entry := merge.CursorEntry{
		"command":     spec.Command,
		"_kai_source": spec.Source,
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

func (a *cursorAdapter) RemoveServer(scope Scope, name string) (bool, error) {
	path, err := a.MCPConfigPath(scope)
	if err != nil {
		return false, err
	}
	f, err := merge.LoadCursor(path)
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

func (a *cursorAdapter) ListManaged(scope Scope) ([]string, error) {
	path, err := a.MCPConfigPath(scope)
	if err != nil {
		return nil, err
	}
	f, err := merge.LoadCursor(path)
	if err != nil {
		return nil, err
	}
	return f.ManagedNames(), nil
}
