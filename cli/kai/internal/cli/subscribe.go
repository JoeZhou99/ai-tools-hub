package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// `kai subscribe <ref>` — pin a package so `kai sync` keeps it
// installed in the requested IDEs. Symmetric `unsubscribe` removes the pin.
//
// Subscriptions are stored server-side per (user, package, ide) so the same
// developer can have different sets per workstation simply by running sync
// from each one. The "any" pseudo-ide subscribes to whichever IDEs are
// detected at sync time.

func newSubscribeCmd() *cobra.Command {
	var ides []string
	cmd := &cobra.Command{
		Use:   "subscribe <ref>",
		Short: "Subscribe to a package; kai sync will keep it installed",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			s := stateFromCmd(c)
			if !s.cfg.LoggedIn() {
				return errors.New("not logged in (run `kai login`)")
			}
			ref, err := parseRef(args[0])
			if err != nil {
				return err
			}
			ctx := c.Context()
			for _, ide := range normalizeSubscriptionIDEs(ides) {
				if err := s.api.Subscribe(ctx, ref.Kind, ref.Ns, ref.Name, ide); err != nil {
					return fmt.Errorf("subscribe %s: %w", ide, err)
				}
				fmt.Printf("  subscribed: %s/%s/%s [%s]\n", ref.Kind, ref.Ns, ref.Name, ide)
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&ides, "ide", []string{"any"},
		"IDE scopes (comma-separated): any | cursor | codex | claude | copilot")
	return cmd
}

func newUnsubscribeCmd() *cobra.Command {
	var ides []string
	cmd := &cobra.Command{
		Use:   "unsubscribe <ref>",
		Short: "Remove a subscription pin (does not uninstall on its own; rerun `sync`)",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			s := stateFromCmd(c)
			if !s.cfg.LoggedIn() {
				return errors.New("not logged in (run `kai login`)")
			}
			ref, err := parseRef(args[0])
			if err != nil {
				return err
			}
			ctx := c.Context()
			for _, ide := range normalizeSubscriptionIDEs(ides) {
				if err := s.api.Unsubscribe(ctx, ref.Kind, ref.Ns, ref.Name, ide); err != nil {
					return fmt.Errorf("unsubscribe %s: %w", ide, err)
				}
				fmt.Printf("  unsubscribed: %s/%s/%s [%s]\n", ref.Kind, ref.Ns, ref.Name, ide)
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&ides, "ide", []string{"any"},
		"IDE scopes (comma-separated): any | cursor | codex | claude | copilot")
	return cmd
}

func newSubscriptionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "subscriptions",
		Short: "List the packages you're subscribed to",
		RunE: func(c *cobra.Command, _ []string) error {
			s := stateFromCmd(c)
			if !s.cfg.LoggedIn() {
				return errors.New("not logged in (run `kai login`)")
			}
			subs, err := s.api.ListSubscriptions(c.Context())
			if err != nil {
				return err
			}
			if len(subs) == 0 {
				fmt.Println("(no subscriptions)")
				return nil
			}
			fmt.Printf("%-32s  %-8s  %-12s\n", "REF", "IDE", "LATEST")
			for _, sub := range subs {
				ref := fmt.Sprintf("%s/%s/%s", sub.Kind, sub.Namespace, sub.Name)
				latest := sub.LatestVer
				if latest == "" {
					latest = "(none)"
				}
				fmt.Printf("%-32s  %-8s  %-12s\n", ref, sub.IDE, latest)
			}
			return nil
		},
	}
}

// normalizeSubscriptionIDEs validates flag input and dedupes it. We accept
// the same labels the server's CHECK constraint enforces.
func normalizeSubscriptionIDEs(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, raw := range in {
		ide := strings.ToLower(strings.TrimSpace(raw))
		switch ide {
		case "any", "cursor", "codex", "claude", "copilot":
			if !seen[ide] {
				seen[ide] = true
				out = append(out, ide)
			}
		}
	}
	if len(out) == 0 {
		out = []string{"any"}
	}
	sort.Strings(out)
	return out
}
