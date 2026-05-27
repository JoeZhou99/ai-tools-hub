package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newSearchCmd(jsonFlag *bool) *cobra.Command {
	var kind string
	cmd := &cobra.Command{
		Use:   "search [query]",
		Short: "Search the registry for MCPs and Skills",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			q := ""
			if len(args) == 1 {
				q = args[0]
			}
			s := stateFromCmd(c)
			pkgs, err := s.api.ListPackages(c.Context(), kind, q)
			if err != nil {
				return err
			}
			if *jsonFlag {
				return json.NewEncoder(os.Stdout).Encode(pkgs)
			}
			if len(pkgs) == 0 {
				fmt.Println("No packages found.")
				return nil
			}
			tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "REF\tLATEST\tDESCRIPTION")
			for _, p := range pkgs {
				ref := fmt.Sprintf("%s/%s/%s", p.Kind, p.Namespace, p.Name)
				ver := p.LatestVer
				if ver == "" {
					ver = "(none)"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\n", ref, ver, truncate(p.Description, 60))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "Filter by kind: mcp | skill")
	return cmd
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
