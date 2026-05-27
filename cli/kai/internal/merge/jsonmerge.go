// Package merge implements non-destructive merging of structured config
// files (mcp.json for Cursor, config.toml for Codex). The cardinal rule for
// every merger:
//
//   - Only add / update / remove keys whose corresponding `_managed_by` marker
//     equals "kai". User-authored keys MUST be preserved verbatim.
//
// We do this with the explicit marker approach instead of separate state
// files because users will eventually edit these files by hand and the
// system has to keep working.
package merge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// CursorEntry is the wire shape of a single MCP server inside Cursor's
// mcp.json under the "mcpServers" key. We do not enumerate every field — we
// pass the raw map through, only enforcing the `_managed_by` marker.
type CursorEntry map[string]any

// CursorFile models the top-level shape of ~/.cursor/mcp.json. Cursor
// permits arbitrary extra top-level keys (forward compat), so we hold them
// in a generic map and only touch `mcpServers`.
type CursorFile struct {
	raw map[string]any
}

// LoadCursor reads (or initializes) Cursor's mcp.json.
func LoadCursor(path string) (*CursorFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &CursorFile{raw: map[string]any{}}, nil
		}
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return &CursorFile{raw: raw}, nil
}

// servers returns the mcpServers map, creating it if absent.
func (f *CursorFile) servers() map[string]any {
	v, ok := f.raw["mcpServers"].(map[string]any)
	if !ok {
		v = map[string]any{}
		f.raw["mcpServers"] = v
	}
	return v
}

// Set adds or updates a managed server entry. The provided entry must
// already include "_managed_by": "kai" — we add it defensively if not.
func (f *CursorFile) Set(name string, entry CursorEntry) error {
	srv := f.servers()
	if existing, ok := srv[name].(map[string]any); ok {
		if !isManaged(existing) {
			return fmt.Errorf("conflict: %q is user-authored; refuse to overwrite (set --force to override)", name)
		}
	}
	entry["_managed_by"] = "kai"
	srv[name] = map[string]any(entry)
	return nil
}

// Remove deletes a managed entry. User entries are left alone.
func (f *CursorFile) Remove(name string) bool {
	srv := f.servers()
	existing, ok := srv[name].(map[string]any)
	if !ok || !isManaged(existing) {
		return false
	}
	delete(srv, name)
	return true
}

// ManagedNames lists names currently owned by kai.
func (f *CursorFile) ManagedNames() []string {
	srv := f.servers()
	out := make([]string, 0, len(srv))
	for k, v := range srv {
		if m, ok := v.(map[string]any); ok && isManaged(m) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Save writes the file atomically with stable key ordering (encoding/json
// already sorts map keys alphabetically).
func (f *CursorFile) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f.raw, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func isManaged(entry map[string]any) bool {
	v, ok := entry["_managed_by"].(string)
	return ok && v == "kai"
}
