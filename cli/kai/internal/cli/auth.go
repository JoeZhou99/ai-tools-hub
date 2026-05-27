package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/org/ai-tools-hub/cli/kai/internal/client"
)

func newLoginCmd() *cobra.Command {
	var (
		devEmail string
		devName  string
	)
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate against the corporate registry (OAuth device flow)",
		Long: `Run the device-code flow to obtain a session token.

In production: a verification URL is printed and you complete sign-in via
the corporate IdP (Feishu OAuth by default).

In dev mode (AUTH_MODE=dev on the server, e.g. local docker-compose):
  --dev-email and --dev-name skip the browser step entirely so e2e tests
  can run unattended.`,
		RunE: func(c *cobra.Command, _ []string) error {
			s := stateFromCmd(c)
			ctx := c.Context()

			dc, err := s.api.DeviceCode(ctx)
			if err != nil {
				return fmt.Errorf("request device code: %w", err)
			}

			if devEmail == "" {
				// Prefer the complete URL (RFC8628 §3.3.1) so the user can
				// open it without retyping a verification code; fall back
				// to the bare URI + code if the server doesn't emit a
				// complete one.
				openURL := dc.VerificationURIComplete
				if openURL == "" {
					openURL = dc.VerificationURI
				}
				fmt.Printf("Open this URL in your browser:\n  %s\n", openURL)
				fmt.Printf("If the page asks, the verification code is: %s\n", dc.UserCode)
				fmt.Printf("Waiting for approval (poll every %ds for up to %ds)…\n", dc.Interval, dc.ExpiresIn)
			}

			// Poll the exchange endpoint. Server-side dev mode resolves
			// immediately; in browser-bound modes the server returns
			// "authorization_pending" until the user clicks Authorize.
			deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)
			for {
				if time.Now().After(deadline) {
					return errors.New("device code expired before approval")
				}
				tok, err := s.api.ExchangeDeviceCode(ctx, client.ExchangeReq{
					DeviceCode:  dc.DeviceCode,
					Email:       devEmail,
					DisplayName: devName,
				})
				if err == nil {
					s.cfg.Token = tok.AccessToken
					s.cfg.UserID = tok.UserID
					s.cfg.Email = tok.Email
					s.cfg.ExpiresAt = tok.ExpiresAt
					if saveErr := s.cfg.Save(); saveErr != nil {
						return fmt.Errorf("save config: %w", saveErr)
					}
					fmt.Printf("Logged in as %s (token expires %s)\n",
						tok.Email, tok.ExpiresAt.Format(time.RFC3339))
					return nil
				}
				if devEmail != "" {
					// Dev mode resolves on first poll — any error is terminal.
					return err
				}
				if !strings.Contains(err.Error(), "authorization_pending") {
					return err
				}
				time.Sleep(time.Duration(dc.Interval) * time.Second)
			}
		},
	}
	cmd.Flags().StringVar(&devEmail, "dev-email", "", "Dev mode: skip browser, use this email")
	cmd.Flags().StringVar(&devName, "dev-name", "", "Dev mode: display name (defaults to email)")
	return cmd
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Forget the cached session token",
		RunE: func(c *cobra.Command, _ []string) error {
			s := stateFromCmd(c)
			s.cfg.Token = ""
			s.cfg.UserID = ""
			s.cfg.Email = ""
			s.cfg.ExpiresAt = time.Time{}
			if err := s.cfg.Save(); err != nil {
				return err
			}
			fmt.Println("Logged out.")
			return nil
		},
	}
}

func newWhoamiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the currently logged-in identity",
		RunE: func(c *cobra.Command, _ []string) error {
			s := stateFromCmd(c)
			if !s.cfg.LoggedIn() {
				return errors.New("not logged in (run `kai login`)")
			}
			fmt.Printf("%s  user_id=%s  registry=%s  expires=%s\n",
				s.cfg.Email, s.cfg.UserID, s.cfg.RegistryURL,
				s.cfg.ExpiresAt.Format(time.RFC3339))
			return nil
		},
	}
}
