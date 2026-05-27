package ide

import (
	"github.com/org/ai-tools-hub/cli/kai/internal/merge"
)

// claudeAdapter writes Claude Code's MCP server configuration.
//
// User scope (per docs.claude.com/en/docs/claude-code/mcp): the canonical
// store is ~/.claude.json with entries at top-level mcpServers — same shape
// `claude mcp add -s user` writes. ~/.claude/settings.json is for general
// settings (hooks, permissions, env, theme) and is *not* read for MCP. An
// earlier version of this adapter wrote there, which silently produced
// installs that never surfaced in /mcp; cleanupLegacyClaudeSettings strips
// those orphans on next write.
//
// Project scope: Claude Code reads project-scope MCP servers from <repo>/.mcp.json,
// the file `claude mcp add -s project` creates. It's designed to be checked
// in and shared with the team; first-time use prompts for trust.
//
// We reuse merge.LoadCursor as the non-destructive editor for ~/.claude.json:
// it only touches the "mcpServers" key and round-trips every other key
// verbatim. <repo>/.mcp.json has the same shape so the same editor works.
type claudeAdapter struct{}

func (a *claudeAdapter) Kind() Kind { return KindClaude }

func (a *claudeAdapter) Detect() bool {
	dir, err := homeJoin(".claude")
	if err != nil {
		return false
	}
	_, err = lstat(dir)
	return err == nil
}

func (a *claudeAdapter) Preflight(Scope) error { return nil }

func (a *claudeAdapter) MCPConfigPath(scope Scope) (string, error) {
	switch scope {
	case ScopeProject:
		return projectJoin(".mcp.json")
	default:
		return homeJoin(".claude.json")
	}
}

// SkillRoot — Claude Code reads SKILL.md from ~/.claude/skills/ (personal) and
// <repo>/.claude/skills/ (project), per code.claude.com/docs/en/skills. Both
// are SupportNative.
func (a *claudeAdapter) SkillRoot(scope Scope) (string, SkillSupport, error) {
	switch scope {
	case ScopeProject:
		p, err := projectJoin(".claude", "skills")
		return p, SupportNative, err
	default:
		p, err := homeJoin(".claude", "skills")
		return p, SupportNative, err
	}
}

func (a *claudeAdapter) SetServer(scope Scope, name string, spec ServerSpec) error {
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
	if err := f.Save(path); err != nil {
		return err
	}
	if scope == ScopeUser {
		return cleanupLegacyClaudeSettings()
	}
	return nil
}

func (a *claudeAdapter) RemoveServer(scope Scope, name string) (bool, error) {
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
	if scope == ScopeUser {
		if err := cleanupLegacyClaudeSettings(); err != nil {
			return removed, err
		}
	}
	return removed, nil
}

func (a *claudeAdapter) ListManaged(scope Scope) ([]string, error) {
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

// cleanupLegacyClaudeSettings strips kai-managed mcpServers entries from
// ~/.claude/settings.json. Earlier kai versions wrote to that file by
// mistake; the entries never took effect (Claude Code does not read MCP from
// settings.json) but they linger as confusing orphans. We only touch entries
// we own (`_managed_by: "kai"`); user-authored content in settings.json is
// preserved.
func cleanupLegacyClaudeSettings() error {
	legacy, err := homeJoin(".claude", "settings.json")
	if err != nil {
		return err
	}
	f, err := merge.LoadCursor(legacy)
	if err != nil {
		return err
	}
	managed := f.ManagedNames()
	if len(managed) == 0 {
		return nil
	}
	for _, n := range managed {
		f.Remove(n)
	}
	return f.Save(legacy)
}
