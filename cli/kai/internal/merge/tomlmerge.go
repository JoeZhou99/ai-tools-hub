package merge

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/pelletier/go-toml/v2"
)

// CodexEntry is the wire shape of a single MCP server in Codex's
// config.toml under the [mcp_servers.<name>] table. We pass through any
// fields Codex understands (command, args, env, transport, ...). The
// `managed_by` field tracks ownership.
type CodexEntry map[string]any

// CodexFile models ~/.codex/config.toml. The TOML library we use
// (pelletier/go-toml/v2) preserves table layout when re-marshaling; we lose
// comments on round-trip but gain correctness. M2 swaps to the AST API for
// comment preservation.
type CodexFile struct {
	raw map[string]any
}

func LoadCodex(path string) (*CodexFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &CodexFile{raw: map[string]any{}}, nil
		}
		return nil, err
	}
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return &CodexFile{raw: raw}, nil
}

func (f *CodexFile) servers() map[string]any {
	v, ok := f.raw["mcp_servers"].(map[string]any)
	if !ok {
		v = map[string]any{}
		f.raw["mcp_servers"] = v
	}
	return v
}

// Set adds or updates a managed entry. The toml table key is the server
// name; we store it as a sub-table.
func (f *CodexFile) Set(name string, entry CodexEntry) error {
	srv := f.servers()
	if existing, ok := srv[name].(map[string]any); ok {
		if !isCodexManaged(existing) {
			return fmt.Errorf("conflict: [mcp_servers.%s] is user-authored; refuse to overwrite", name)
		}
	}
	entry["managed_by"] = "kai"
	srv[name] = map[string]any(entry)
	return nil
}

func (f *CodexFile) Remove(name string) bool {
	srv := f.servers()
	existing, ok := srv[name].(map[string]any)
	if !ok || !isCodexManaged(existing) {
		return false
	}
	delete(srv, name)
	return true
}

func (f *CodexFile) ManagedNames() []string {
	srv := f.servers()
	out := make([]string, 0, len(srv))
	for k, v := range srv {
		if m, ok := v.(map[string]any); ok && isCodexManaged(m) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (f *CodexFile) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := toml.Marshal(f.raw)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func isCodexManaged(entry map[string]any) bool {
	v, ok := entry["managed_by"].(string)
	return ok && v == "kai"
}
