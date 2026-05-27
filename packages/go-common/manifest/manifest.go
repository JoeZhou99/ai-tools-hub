// Package manifest provides canonical hashing for MCP/Skill manifests.
//
// The integrity claim ("artifact_sha") for an MCP version is over the manifest
// JSON itself — there is no separate artifact archive for stdio-mode servers.
// Publisher and installer must agree on a canonical byte sequence to hash, or
// trivial differences (key order, whitespace, jsonb round-trip) will cause
// false sha mismatches.
//
// We canonicalize by round-tripping through encoding/json: Unmarshal into
// any (sorts map keys lexicographically when re-marshaled), then Marshal.
// This matches Postgres jsonb's "no significant whitespace, no duplicate
// keys" model closely enough that publisher-side and installer-side hashes
// agree after a DB round-trip.
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// CanonicalSHA256 returns the lowercase-hex sha256 of the canonical form
// of m. m must be valid JSON; non-JSON input is an error.
func CanonicalSHA256(m json.RawMessage) (string, error) {
	if len(m) == 0 {
		return "", fmt.Errorf("manifest is empty")
	}
	var v any
	if err := json.Unmarshal(m, &v); err != nil {
		return "", fmt.Errorf("manifest is not JSON: %w", err)
	}
	canon, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("re-marshal manifest: %w", err)
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:]), nil
}
