// Package skill handles the local-filesystem side of agent skills:
//
//   - Pack:  walk a directory and produce a deterministic .tgz tarball plus
//     its sha256 — used by `kai publish --from-dir`.
//   - Install: mint an install token, download the tarball through portal-api,
//     verify the sha256 against the registry, then extract into one or more
//     IDE-specific roots (e.g. ~/.claude/skills/<ns>/<name>/).
//   - Uninstall / ListManaged: scoped to leaves carrying our managed marker,
//     so we never touch user-authored skill directories.
//
// The marker file (.kai-managed.json) is the same idea as the
// "_managed_by": "kai" key the merge package writes into mcp.json /
// config.toml. Anything without the marker is left alone.
package skill

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/org/ai-tools-hub/cli/kai/internal/client"
)

// ManagedMarker is the sentinel file the CLI drops in every extracted skill
// leaf. Its presence + ManagedBy=="kai" is what authorizes uninstall.
const ManagedMarker = ".kai-managed.json"

// Marker is the on-disk shape of ManagedMarker. Mirrors the shape the
// merge package writes into mcp.json so `kai doctor` has uniform data.
type Marker struct {
	Source      string    `json:"source"` // registry/skill/<ns>/<name>@<ver>
	Kind        string    `json:"kind"`
	Namespace   string    `json:"namespace"`
	Name        string    `json:"name"`
	Semver      string    `json:"semver"`
	ArtifactSHA string    `json:"artifact_sha"`
	InstalledAt time.Time `json:"installed_at"`
	ManagedBy   string    `json:"managed_by"`
}

// Ref is a parsed package reference scoped to the skill subsystem so callers
// don't have to import the cli command package.
type Ref struct {
	Kind, Namespace, Name, Semver string
}

func (r Ref) String() string {
	return fmt.Sprintf("%s/%s/%s@%s", r.Kind, r.Namespace, r.Name, r.Semver)
}

// Pack creates a deterministic gzip-compressed tarball of srcDir at outPath
// and returns its size in bytes plus sha256 hex. Files are written in
// lexicographic order so the same directory always produces the same archive
// (modulo file mtimes, which we zero out) — important for "is the artifact
// I'm uploading the same one we already published?" checks.
func Pack(srcDir, outPath string) (size int64, sha256hex string, err error) {
	out, err := os.Create(outPath)
	if err != nil {
		return 0, "", err
	}
	defer func() {
		if cerr := out.Close(); err == nil && cerr != nil {
			err = cerr
		}
	}()

	hash := sha256.New()
	multi := io.MultiWriter(out, hash)
	gz := gzip.NewWriter(multi)
	tw := tar.NewWriter(gz)

	walkErr := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, relErr := filepath.Rel(srcDir, path)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		hdr, hdrErr := tar.FileInfoHeader(info, "")
		if hdrErr != nil {
			return hdrErr
		}
		hdr.Name = filepath.ToSlash(rel)
		// Zero out non-content fields so two packs of the same tree are
		// byte-identical.
		hdr.ModTime = time.Time{}
		hdr.AccessTime = time.Time{}
		hdr.ChangeTime = time.Time{}
		hdr.Uid = 0
		hdr.Gid = 0
		hdr.Uname = ""
		hdr.Gname = ""
		if d.IsDir() {
			hdr.Name = strings.TrimSuffix(hdr.Name, "/") + "/"
		}
		if writeErr := tw.WriteHeader(hdr); writeErr != nil {
			return writeErr
		}
		if d.IsDir() || !info.Mode().IsRegular() {
			return nil
		}
		f, openErr := os.Open(path)
		if openErr != nil {
			return openErr
		}
		defer func() { _ = f.Close() }()
		_, copyErr := io.Copy(tw, f)
		return copyErr
	})
	if walkErr != nil {
		_ = tw.Close()
		_ = gz.Close()
		return 0, "", walkErr
	}
	if twErr := tw.Close(); twErr != nil {
		_ = gz.Close()
		return 0, "", twErr
	}
	if gzErr := gz.Close(); gzErr != nil {
		return 0, "", gzErr
	}
	stat, err := os.Stat(outPath)
	if err != nil {
		return 0, "", err
	}
	return stat.Size(), hex.EncodeToString(hash.Sum(nil)), nil
}

// Installer downloads + extracts skill tarballs into one or more roots.
type Installer struct {
	api     *client.Client
	http    *http.Client
	baseURL string
}

// NewInstaller wires the installer against the same registry base URL the
// CLI is talking to. The api client must already carry a session token.
func NewInstaller(api *client.Client, baseURL string) *Installer {
	return &Installer{
		api:     api,
		http:    &http.Client{Timeout: 60 * time.Second},
		baseURL: baseURL,
	}
}

// leafName flattens a (namespace, name) pair into the single-segment
// directory name kai uses on disk. Claude Code, Cursor, and Codex all
// auto-discover Skills exactly one level under their root (per the
// agentskills.io layout: `<root>/<skill-name>/SKILL.md`), so a deeper
// `<root>/<ns>/<name>/SKILL.md` tree is silently ignored. We compose
// "<ns>-<name>" — same shape MCP entry keys use — so the registry
// `<ns>/<name>` identity stays recoverable without colliding when two
// namespaces ship a skill of the same name.
func leafName(ns, name string) string { return ns + "-" + name }

// Install fetches the version artifact and extracts a copy under
// `<root>/<ns>-<name>/` for every root in `roots`. Returns the list of leaf
// directories created. The wantSHA argument may be empty to skip the check;
// pass the value from the registry to verify integrity.
func (i *Installer) Install(
	ctx context.Context,
	ref Ref,
	wantSHA string,
	roots []string,
) ([]string, error) {
	if ref.Kind != "skill" {
		return nil, fmt.Errorf("skill.Install: kind must be 'skill', got %q", ref.Kind)
	}
	if len(roots) == 0 {
		return nil, errors.New("no skill roots to materialize into")
	}

	tok, err := i.api.CreateInstallToken(ctx, client.InstallTokenReq{
		Kind: ref.Kind, Ns: ref.Namespace, Name: ref.Name, Semver: ref.Semver,
	})
	if err != nil {
		return nil, fmt.Errorf("install token: %w", err)
	}

	data, gotSHA, err := i.download(ctx, tok.URL)
	if err != nil {
		return nil, err
	}
	if wantSHA != "" && !strings.EqualFold(gotSHA, wantSHA) {
		return nil, fmt.Errorf(
			"artifact sha mismatch: registry says %s, got %s — refusing to install",
			wantSHA, gotSHA)
	}

	out := make([]string, 0, len(roots))
	for _, root := range roots {
		leaf := filepath.Join(root, leafName(ref.Namespace, ref.Name))
		if err := safeReplaceLeaf(leaf, data); err != nil {
			return nil, fmt.Errorf("extract %s: %w", leaf, err)
		}
		m := Marker{
			Source:      "registry/" + ref.String(),
			Kind:        ref.Kind,
			Namespace:   ref.Namespace,
			Name:        ref.Name,
			Semver:      ref.Semver,
			ArtifactSHA: gotSHA,
			InstalledAt: time.Now().UTC(),
			ManagedBy:   "kai",
		}
		if err := writeMarker(leaf, m); err != nil {
			return nil, err
		}
		out = append(out, leaf)
	}
	return out, nil
}

// Uninstall deletes the leaf directory under `<root>/<ns>-<name>` IF it
// carries the kai managed marker. User-authored directories are left
// untouched.
func Uninstall(root, ns, name string) (bool, error) {
	leaf := filepath.Join(root, leafName(ns, name))
	m, err := readMarker(leaf)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if m.ManagedBy != "kai" {
		return false, nil
	}
	if err := os.RemoveAll(leaf); err != nil {
		return false, err
	}
	return true, nil
}

// ListManaged enumerates every kai-managed leaf directly under root.
// Returned values are "<ns>/<name>" — reconstructed from each leaf's marker
// rather than its directory name, so a future rename of leafName() can't
// silently corrupt the public key format used by sync and doctor.
func ListManaged(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		leaf := filepath.Join(root, e.Name())
		m, err := readMarker(leaf)
		if err != nil || m.ManagedBy != "kai" {
			continue
		}
		out = append(out, m.Namespace+"/"+m.Name)
	}
	return out, nil
}

// download fetches the full body of the install URL and returns the bytes
// plus their sha256 hex. portal-api responds with a 302 to a presigned MinIO
// URL; net/http follows the redirect by default.
func (i *Installer) download(ctx context.Context, urlPath string) ([]byte, string, error) {
	base, err := url.Parse(i.baseURL)
	if err != nil {
		return nil, "", err
	}
	full, err := base.Parse(urlPath)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, full.String(), nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := i.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return nil, "", fmt.Errorf("download %s: status %d: %s", full.String(), resp.StatusCode, string(body))
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(body)
	return body, hex.EncodeToString(sum[:]), nil
}

// safeReplaceLeaf wipes any pre-existing leaf and writes the tarball contents
// into a fresh directory at that path. Path-traversal entries are rejected.
func safeReplaceLeaf(leaf string, data []byte) error {
	if err := os.RemoveAll(leaf); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(leaf, 0o755); err != nil {
		return err
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("gunzip: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		clean := filepath.Clean(hdr.Name)
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") || strings.Contains(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("rejecting unsafe tar entry %q", hdr.Name)
		}
		target := filepath.Join(leaf, clean)
		mode := os.FileMode(hdr.Mode) & 0o777
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, mode|0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if mode == 0 {
				mode = 0o644
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				_ = f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			// Ignore symlinks and hardlinks for safety — anything that
			// matters in a Skill should be a regular file.
			continue
		default:
			// Unknown type — skip.
			continue
		}
	}
}

func writeMarker(leaf string, m Marker) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(filepath.Join(leaf, ManagedMarker), b, 0o644)
}

func readMarker(leaf string) (*Marker, error) {
	b, err := os.ReadFile(filepath.Join(leaf, ManagedMarker))
	if err != nil {
		return nil, err
	}
	var m Marker
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// ReadMarker is the exported version of readMarker used by `kai doctor` to
// compare installed skill versions across multiple IDE roots without
// re-implementing the on-disk layout.
func ReadMarker(leaf string) (*Marker, error) { return readMarker(leaf) }
