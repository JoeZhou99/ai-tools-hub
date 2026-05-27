package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"github.com/spf13/cobra"

	"github.com/org/ai-tools-hub/cli/kai/internal/client"
	"github.com/org/ai-tools-hub/cli/kai/internal/skill"
	commonmanifest "github.com/org/ai-tools-hub/packages/go-common/manifest"
)

// semverRE mirrors the portal-api check so `kai publish` fails locally with a
// helpful message instead of a round-trip 400. Keep these two regexes in sync;
// the canonical policy lives in services/portal-api/internal/api/api.go and
// migration 0004_semver_constraint.up.sql.
var semverRE = regexp.MustCompile(
	`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)` +
		`(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?$`,
)

func newPublishCmd() *cobra.Command {
	var (
		manifestPath string
		artifactPath string
		fromDir      string
		visibility   string
		ownerTeam    string
	)
	cmd := &cobra.Command{
		Use:   "publish <ref>",
		Short: "Publish a new MCP/Skill version",
		Long: `Publish a new version of a package.

The ref is <kind>/<namespace>/<name>@<semver> — kind is "mcp" or "skill",
namespace is your team slug, name is the package name, and semver is the
version you want to publish (must not already exist).

Two input modes are supported:

  --from-dir <dir>          Read <dir>/manifest.json as the manifest, tar+gzip
                            the entire directory into the artifact, and upload.
                            This is the canonical mode for skills.

  --manifest path/to/m.json  Use a stand-alone manifest. Optionally combine
  [--artifact path/to.tgz]   with --artifact for a pre-packed tarball. Without
                            --artifact, the server registers the manifest only
                            (suitable for "stdio + npx" mcps).`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// Validate args before checking auth so a typo'd version doesn't
			// hide behind a "not logged in" error.
			ref, err := parseRef(args[0])
			if err != nil {
				return err
			}
			if ref.Semver == "" {
				return errors.New("publish ref requires @<semver>")
			}
			if !semverRE.MatchString(ref.Semver) {
				return fmt.Errorf(
					"version %q is not valid SemVer 2.0.0\n"+
						"  examples: 1.0.0, 0.10.2-rc.1, 2025.3.27\n"+
						"  rules:    MAJOR.MINOR.PATCH (no leading zeros), optional -prerelease,\n"+
						"            no 'v' prefix, no '+build' metadata",
					ref.Semver)
			}
			s := stateFromCmd(c)
			if !s.cfg.LoggedIn() {
				return errors.New("not logged in (run `kai login`)")
			}

			// --from-dir is mutually exclusive with --manifest/--artifact.
			if fromDir != "" {
				if manifestPath != "" || artifactPath != "" {
					return errors.New("--from-dir cannot be combined with --manifest/--artifact")
				}
				manifestPath = filepath.Join(fromDir, "manifest.json")
				tarPath, packErr := packDirToTemp(fromDir)
				if packErr != nil {
					return fmt.Errorf("pack %s: %w", fromDir, packErr)
				}
				defer os.Remove(tarPath)
				artifactPath = tarPath
			}
			if manifestPath == "" {
				return errors.New("--manifest or --from-dir is required")
			}
			if ref.Kind == "skill" && artifactPath == "" {
				return errors.New("kind=skill requires either --from-dir or both --manifest and --artifact")
			}
			manifestRaw, err := os.ReadFile(manifestPath)
			if err != nil {
				return fmt.Errorf("read manifest: %w", err)
			}
			// Validate it's at least valid JSON before sending.
			if !json.Valid(manifestRaw) {
				return fmt.Errorf("manifest %s is not valid JSON", manifestPath)
			}

			// We pull display_name and description out of the manifest (best
			// effort) so the publisher doesn't have to repeat themselves.
			meta := struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			}{}
			_ = json.Unmarshal(manifestRaw, &meta)
			displayName := meta.Name
			if displayName == "" {
				displayName = ref.Name
			}

			req := client.PublishReq{
				DisplayName: displayName,
				Description: meta.Description,
				Visibility:  visibility,
				OwnerTeam:   ownerTeam,
				Tags:        []string{},
				Semver:      ref.Semver,
				Manifest:    json.RawMessage(manifestRaw),
			}

			ctx := c.Context()

			if artifactPath != "" {
				// Two-phase: get presign URL, PUT bytes, then re-publish with URI/SHA.
				resp, p1Err := s.api.Publish(ctx, ref.Kind, ref.Ns, ref.Name, req)
				if p1Err != nil {
					return fmt.Errorf("publish (phase 1): %w", p1Err)
				}
				if resp.PresignURL == "" {
					return errors.New("server didn't issue a presign url for upload")
				}
				sum, putErr := putArtifact(resp.PresignURL, artifactPath)
				if putErr != nil {
					return putErr
				}
				req.ArtifactURI = resp.ArtifactURI
				req.ArtifactSHA = sum
				resp2, p2Err := s.api.Publish(ctx, ref.Kind, ref.Ns, ref.Name, req)
				if p2Err != nil {
					return fmt.Errorf("publish (phase 2): %w", p2Err)
				}
				if resp2.Status == "pending_approval" {
					fmt.Println(resp2.Message)
					return nil
				}
				fmt.Printf("Published %s/%s/%s@%s (version_id=%s)\n",
					ref.Kind, ref.Ns, ref.Name, ref.Semver, resp2.VersionID)
				return nil
			}

			// No artifact path: still send the publish call but with a sentinel
			// artifact_uri so the server skips the presign branch.
			req.ArtifactURI = "inline://manifest"
			canonSHA, hashErr := commonmanifest.CanonicalSHA256(manifestRaw)
			if hashErr != nil {
				return fmt.Errorf("hash manifest: %w", hashErr)
			}
			req.ArtifactSHA = canonSHA
			resp, err := s.api.Publish(ctx, ref.Kind, ref.Ns, ref.Name, req)
			if err != nil {
				return fmt.Errorf("publish: %w", err)
			}
			if resp.Status == "pending_approval" {
				fmt.Println(resp.Message)
				return nil
			}
			fmt.Printf("Published %s/%s/%s@%s (version_id=%s, manifest-only)\n",
				ref.Kind, ref.Ns, ref.Name, ref.Semver, resp.VersionID)
			return nil
		},
	}
	cmd.Flags().StringVar(&manifestPath, "manifest", "", "Path to mcp.json / manifest.json (use this OR --from-dir)")
	cmd.Flags().StringVar(&artifactPath, "artifact", "", "Path to a pre-packed .tgz artifact (optional, mcp only)")
	cmd.Flags().StringVar(&fromDir, "from-dir", "", "Source directory; auto-tars and reads manifest.json (canonical for skills)")
	cmd.Flags().StringVar(&visibility, "visibility", "internal", "private | internal | public")
	cmd.Flags().StringVar(&ownerTeam, "team", "", "Owner team id (e.g. t_platform)")
	return cmd
}

// packDirToTemp tars+gzips dir into a freshly-created temp file and returns
// its path. The caller is responsible for deleting the temp file.
func packDirToTemp(dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	tmp, err := os.CreateTemp("", "kai-skill-*.tgz")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	if _, _, err := skill.Pack(dir, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

func putArtifact(uploadURL, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return "", err
	}
	// Hash & upload in two passes (small artifacts assumed in M1; M2 streams).
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	req, err := http.NewRequest(http.MethodPut, uploadURL, f)
	if err != nil {
		return "", err
	}
	req.ContentLength = stat.Size()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("upload failed: %s", resp.Status)
	}
	return hex.EncodeToString(hash[:]), nil
}
