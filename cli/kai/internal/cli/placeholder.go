package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// placeholderRE matches ${KEY} and ${KEY:-default} in manifest strings.
// Aligned with Claude Code's own .mcp.json shell-style interpolation, so a
// manifest that runs through kai install also runs as a hand-written
// .mcp.json entry. Matches:
//
//	${WORKSPACE}             -> name="WORKSPACE", default=""
//	${PORT:-8080}            -> name="PORT",      default="8080"
//
// KEY is restricted to [A-Za-z_][A-Za-z0-9_]* (the standard env-var alphabet)
// so an accidental "${...}" in a manifest's example URL or doc string isn't
// treated as a placeholder.
var placeholderRE = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)

// parseVarFlags turns a slice of "--var KEY=VAL" arguments into a map.
// A value of "" is allowed (caller may want to deliberately set an empty
// string), but a missing "=" is an error.
func parseVarFlags(flags []string) (map[string]string, error) {
	out := make(map[string]string, len(flags))
	for _, raw := range flags {
		eq := strings.IndexByte(raw, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("--var must be KEY=VALUE, got %q", raw)
		}
		k := raw[:eq]
		if !isVarName(k) {
			return nil, fmt.Errorf("--var key %q is not a valid identifier", k)
		}
		out[k] = raw[eq+1:]
	}
	return out, nil
}

func isVarName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		isAlpha := (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_'
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if i > 0 && !isAlpha && !isDigit {
			return false
		}
	}
	return true
}

// expandPlaceholders walks args + env, substitutes every ${KEY}/${KEY:-default}
// it finds against vars, and returns the new args/env. If any placeholder
// resolves to neither a user-supplied value nor a default, it is collected and
// returned in `missing` — the caller decides whether to fail.
//
// declared is the set of placeholders the manifest itself authored as
// "expected" (e.g. via packageArguments[].name). It is used purely to enrich
// the error message when something is missing — placeholders found in the
// raw args/env that are NOT in declared still get expanded, this is just for
// humans.
func expandPlaceholders(
	args []string,
	env map[string]string,
	vars map[string]string,
	declared map[string]argDoc,
) (newArgs []string, newEnv map[string]string, missing []missingVar) {
	newArgs = make([]string, len(args))
	for i, a := range args {
		newArgs[i], missing = expandOne(a, vars, declared, missing)
	}
	if len(env) > 0 {
		newEnv = make(map[string]string, len(env))
		// Iterate in sorted order so error messages are stable across runs.
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			newEnv[k], missing = expandOne(env[k], vars, declared, missing)
		}
	}
	return newArgs, newEnv, dedupeMissing(missing)
}

func expandOne(
	s string, vars map[string]string, declared map[string]argDoc, missing []missingVar,
) (string, []missingVar) {
	return placeholderRE.ReplaceAllStringFunc(s, func(match string) string {
		groups := placeholderRE.FindStringSubmatch(match)
		key, def := groups[1], groups[2]
		if v, ok := vars[key]; ok {
			return v
		}
		// No --var supplied; fall back to the manifest default if any.
		if strings.Contains(match, ":-") {
			return def
		}
		// Truly missing.
		missing = append(missing, missingVar{Name: key, Doc: declared[key]})
		return match
	}), missing
}

func dedupeMissing(in []missingVar) []missingVar {
	seen := make(map[string]struct{}, len(in))
	out := make([]missingVar, 0, len(in))
	for _, m := range in {
		if _, ok := seen[m.Name]; ok {
			continue
		}
		seen[m.Name] = struct{}{}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

type missingVar struct {
	Name string
	Doc  argDoc // zero value is fine if the manifest didn't declare it
}

// argDoc captures the human-facing fields from one packageArguments[] or
// environmentVariables[] entry of an MCP-registry-style manifest. We only
// pull description / isSecret / isRequired since those drive the error
// message; the rest of the schema (format, choices, default, etc.) is
// preserved verbatim in the manifest jsonb but not consulted at install time.
type argDoc struct {
	Description string
	IsSecret    bool
	IsRequired  bool
	IsEnv       bool // true => declared under environmentVariables[], false => packageArguments[]
}

// extractDeclaredVars reads packageArguments[] and environmentVariables[] out
// of the manifest. Both shapes are accepted at top level OR nested under
// "runtime". Unknown shapes are tolerated — kai will still expand any
// ${...} it sees in args/env, this just controls how missing-value errors
// are explained to the user.
func extractDeclaredVars(manifest json.RawMessage) map[string]argDoc {
	out := map[string]argDoc{}
	if len(manifest) == 0 {
		return out
	}
	var generic map[string]any
	if err := json.Unmarshal(manifest, &generic); err != nil {
		return out
	}
	src := generic
	if rt, ok := generic["runtime"].(map[string]any); ok {
		// Allow either location; runtime.* takes precedence if both present.
		_ = rt
	}
	collect := func(key string, isEnv bool) {
		raw, ok := src[key].([]any)
		if !ok {
			if rt, rok := src["runtime"].(map[string]any); rok {
				raw, ok = rt[key].([]any)
			}
		}
		if !ok {
			return
		}
		for _, e := range raw {
			m, ok := e.(map[string]any)
			if !ok {
				continue
			}
			name, _ := m["name"].(string)
			if name == "" {
				continue
			}
			doc := argDoc{IsEnv: isEnv}
			doc.Description, _ = m["description"].(string)
			if v, ok := m["isSecret"].(bool); ok {
				doc.IsSecret = v
			}
			if v, ok := m["isRequired"].(bool); ok {
				doc.IsRequired = v
			}
			out[name] = doc
		}
	}
	collect("environmentVariables", true)
	collect("packageArguments", false)
	return out
}

// formatMissing renders missing placeholders into a multi-line user-facing
// error message. Per-variable lines pull the manifest description so the
// user knows what to pass.
func formatMissing(ref string, missing []missingVar) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s requires values for %d placeholder(s):\n", ref, len(missing))
	for _, m := range missing {
		kind := "arg"
		if m.Doc.IsEnv {
			kind = "env"
		}
		secret := ""
		if m.Doc.IsSecret {
			secret = " [secret]"
		}
		desc := m.Doc.Description
		if desc == "" {
			desc = "(no description in manifest)"
		}
		fmt.Fprintf(&b, "  --var %s=…  (%s%s) %s\n", m.Name, kind, secret, desc)
	}
	b.WriteString("\nRe-run with --var KEY=VALUE for each. Use ${KEY:-default} in the manifest to make a placeholder optional.")
	return b.String()
}
