package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/org/ai-tools-hub/cli/kai/internal/config"
)

func newSecretCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "secret",
		Short: "Manage local secrets (env values injected into MCP servers)",
	}
	cmd.AddCommand(
		newSecretSetCmd(),
		newSecretGetCmd(),
		newSecretDeleteCmd(),
		newSecretListCmd(),
	)
	return cmd
}

func newSecretSetCmd() *cobra.Command {
	var valueFlag string
	cmd := &cobra.Command{
		Use:   "set <name>",
		Short: "Set a secret value",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := args[0]
			value := valueFlag
			if value == "" {
				fmt.Fprint(os.Stderr, "Enter secret value: ")
				scanner := bufio.NewScanner(os.Stdin)
				if scanner.Scan() {
					value = strings.TrimSpace(scanner.Text())
				}
				if err := scanner.Err(); err != nil {
					return fmt.Errorf("read stdin: %w", err)
				}
				if value == "" {
					return fmt.Errorf("secret value cannot be empty")
				}
			}
			sec, err := config.LoadSecrets()
			if err != nil {
				return err
			}
			sec.Set(name, value)
			if err := sec.Save(); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "secret %q saved\n", name)
			return nil
		},
	}
	cmd.Flags().StringVar(&valueFlag, "value", "", "Secret value (reads from stdin if omitted)")
	return cmd
}

func newSecretGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Print a secret value",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			sec, err := config.LoadSecrets()
			if err != nil {
				return err
			}
			val, ok := sec.Get(args[0])
			if !ok {
				return fmt.Errorf("secret %q not found", args[0])
			}
			fmt.Println(val)
			return nil
		},
	}
}

func newSecretDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a secret",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			sec, err := config.LoadSecrets()
			if err != nil {
				return err
			}
			if !sec.Delete(args[0]) {
				return fmt.Errorf("secret %q not found", args[0])
			}
			if err := sec.Save(); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "secret %q deleted\n", args[0])
			return nil
		},
	}
}

func newSecretListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all secret names",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			sec, err := config.LoadSecrets()
			if err != nil {
				return err
			}
			for _, name := range sec.List() {
				fmt.Println(name)
			}
			return nil
		},
	}
}
