package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	commonmanifest "github.com/org/ai-tools-hub/packages/go-common/manifest"
)

// newCanonSHACmd is a low-level helper exposing the registry's canonical
// manifest hash. Use it to recompute the artifact_sha that should be stored
// in versions.artifact_sha for an MCP version, or to debug sha mismatches.
//
// Reads JSON from --file or stdin, writes the lowercase hex digest to stdout.
// Useful in tools/seed-mirror.sh and CI sanity-checks.
func newCanonSHACmd() *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "canon-sha",
		Short: "Print the canonical sha256 of an MCP manifest",
		Long: `Compute the canonical sha256 of an MCP manifest exactly the way kai
install verifies it. Reads JSON from --file (or stdin if omitted) and prints
the lowercase hex digest to stdout, with a trailing newline.

This is the value that belongs in versions.artifact_sha for MCPs whose
artifact_uri is a remote package reference (npm:/pip:/oci:) — the manifest
itself is what we hash since there's no archive to compare against.`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var raw []byte
			var err error
			if file == "" || file == "-" {
				raw, err = io.ReadAll(os.Stdin)
			} else {
				raw, err = os.ReadFile(file)
			}
			if err != nil {
				return fmt.Errorf("read manifest: %w", err)
			}
			sum, err := commonmanifest.CanonicalSHA256(json.RawMessage(raw))
			if err != nil {
				return err
			}
			fmt.Println(sum)
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Path to manifest JSON; '-' or omitted reads stdin")
	return cmd
}
