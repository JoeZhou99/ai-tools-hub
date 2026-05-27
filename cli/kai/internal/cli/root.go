// Package cli wires the cobra command tree. main() defers entirely to this
// package so the same surface can be tested from Go code if desired.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/org/ai-tools-hub/cli/kai/internal/client"
	"github.com/org/ai-tools-hub/cli/kai/internal/config"
)

// refreshThreshold is how close to expiry we silently swap the token.
// portal-api session JWTs default to 1 hour, so 5 min gives every command
// a comfortable buffer to finish without the token dying mid-flight. The
// refresh endpoint requires the *current* JWT to still be valid (see
// api.go authRefresh), so we must act before the deadline, not after.
const refreshThreshold = 5 * time.Minute

// Execute is the cobra entry point.
func Execute() {
	root := newRootCmd()
	ctx, cancel := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	upgradeCh := startUpgradeCheck()
	err := root.ExecuteContext(ctx)
	printUpgradeHint(upgradeCh)
	if err != nil {
		fmt.Fprintln(os.Stderr, "kai:", err)
		os.Exit(1)
	}
}

// runtimeState is shared across subcommands via cobra's PersistentPreRun.
type runtimeState struct {
	cfg *config.Config
	api *client.Client
}

const stateKey = "kai.state"

func newRootCmd() *cobra.Command {
	var (
		registryFlag string
		jsonFlag     bool
	)
	cmd := &cobra.Command{
		Use:           "kai",
		Short:         "Enterprise CLI for installing & publishing MCPs and Skills",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			if registryFlag != "" {
				cfg.RegistryURL = registryFlag
			}
			if cfg.RegistryURL == "" {
				cfg.RegistryURL = defaultRegistry()
			}
			api, err := client.New(cfg.RegistryURL, cfg.Token)
			if err != nil {
				return err
			}
			// Silent token refresh: when the cached JWT is close to expiry
			// but still valid, swap it for a fresh one before any subcommand
			// runs. Errors here are non-fatal — if refresh fails the
			// subcommand will get a 401 and prompt for kai login, which is
			// the right end state. Login and logout intentionally skip the
			// refresh attempt: login because there's nothing to refresh
			// yet, logout because we're about to throw the token away.
			if shouldRefresh(cfg, c.Name()) {
				if tok, refErr := api.Refresh(c.Context()); refErr == nil {
					cfg.Token = tok.AccessToken
					cfg.UserID = tok.UserID
					cfg.Email = tok.Email
					cfg.ExpiresAt = tok.ExpiresAt
					if saveErr := cfg.Save(); saveErr == nil {
						api = api.WithToken(tok.AccessToken)
					}
				}
			}
			c.SetContext(context.WithValue(c.Context(), ctxKey(stateKey), &runtimeState{
				cfg: cfg, api: api,
			}))
			return nil
		},
	}
	cmd.PersistentFlags().StringVar(&registryFlag, "registry", "", "Override registry URL (default: $KAI_REGISTRY or http://localhost:8080)")
	cmd.PersistentFlags().BoolVar(&jsonFlag, "json", false, "Machine-readable output where supported")

	cmd.AddCommand(
		newVersionCmd(),
		newLoginCmd(),
		newLogoutCmd(),
		newWhoamiCmd(),
		newSearchCmd(&jsonFlag),
		newInstallCmd(),
		newUninstallCmd(),
		newPublishCmd(),
		newDoctorCmd(),
		newSyncCmd(),
		newSubscribeCmd(),
		newUnsubscribeCmd(),
		newSubscriptionsCmd(),
		newSecretCmd(),
		newCanonSHACmd(),
	)
	return cmd
}

type ctxKey string

func stateFromCmd(c *cobra.Command) *runtimeState {
	v, _ := c.Context().Value(ctxKey(stateKey)).(*runtimeState)
	return v
}

func defaultRegistry() string {
	if v := os.Getenv("KAI_REGISTRY"); v != "" {
		return v
	}
	return "http://localhost:8080"
}

// shouldRefresh decides whether PersistentPreRunE should attempt a silent
// token swap. We skip:
//
//   - commands that don't need a session (login itself, logout, version)
//   - configs with no cached token (user has never logged in)
//   - tokens already past expiry (refresh requires a valid JWT; expired
//     tokens must restart via kai login)
//   - tokens with plenty of life left
//
// The threshold lives in refreshThreshold so the unit tests can pin it.
func shouldRefresh(cfg *config.Config, cmdName string) bool {
	switch cmdName {
	case "login", "logout", "version", "kai":
		return false
	}
	if cfg.Token == "" || cfg.ExpiresAt.IsZero() {
		return false
	}
	remaining := time.Until(cfg.ExpiresAt)
	return remaining > 0 && remaining < refreshThreshold
}
