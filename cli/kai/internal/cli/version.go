package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Version is overwritten via -ldflags at release time.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version, commit, and build date",
		Run: func(c *cobra.Command, _ []string) {
			fmt.Printf("kai %s (%s) %s\n", Version, Commit, BuildDate)
		},
	}
}
