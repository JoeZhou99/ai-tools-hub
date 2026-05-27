package cli

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/org/ai-tools-hub/cli/kai/internal/client"
	"github.com/org/ai-tools-hub/cli/kai/internal/ide"
	"github.com/org/ai-tools-hub/cli/kai/internal/skill"
)

// `kai sync` reconciles every detected IDE against the user's
// server-side subscriptions:
//
//   * for each (package, ide) we're subscribed to, install latest if missing
//   * for each entry we currently manage that's NOT in the desired set,
//     remove it (treats subscriptions as the source of truth)
//   * for each entry whose underlying package vanished from the catalog,
//     remove it (drift safety net, independent of subs)
//
// **Destructive removals are gated behind --apply** (or --dry-run for a
// preview-only run). Pure additive runs — installing new subscriptions
// without any removals — proceed without the flag, since they can't
// surprise the user. This split prevents the "kai sync nuked my
// hand-installed packages" footgun that new users hit on their first run.

func newSyncCmd() *cobra.Command {
	var dryRun bool
	var scopeFlag string
	var yes bool
	var force bool
	var apply bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Reconcile IDE entries against your server-side subscriptions",
		RunE: func(c *cobra.Command, _ []string) error {
			s := stateFromCmd(c)
			if !s.cfg.LoggedIn() {
				return errors.New("not logged in (run `kai login`)")
			}
			if dryRun && apply {
				return errors.New("--dry-run and --apply are mutually exclusive")
			}
			scope, err := resolveScope(scopeFlag)
			if err != nil {
				return err
			}
			ctx := c.Context()
			subs, err := s.api.ListSubscriptions(ctx)
			if err != nil {
				return fmt.Errorf("list subscriptions: %w", err)
			}
			catalog, err := loadCatalogIndex(ctx, s.api)
			if err != nil {
				return fmt.Errorf("load catalog: %w", err)
			}

			adapters := ide.AdaptersFor(nil)

			// Preflight even in --dry-run: a user previewing a sync against
			// a vulnerable Codex should still see the warning.
			recoverable, err := runPreflight(adapters, scope)
			if err != nil {
				return err
			}
			adapters, err = handlePreflight(adapters, recoverable, force)
			if err != nil {
				return err
			}

			// Project scope edits files in the user's repo across every
			// adapter + kind, so we surface the full path list once before
			// reconciliation runs. Dry-run mode skips the prompt because
			// nothing will be written.
			if !dryRun && scope == ide.ScopeProject {
				mcpPaths, err := plannedPaths(adapters, scope, "mcp")
				if err != nil {
					return err
				}
				skillPaths, err := plannedPaths(adapters, scope, "skill")
				if err != nil {
					return err
				}
				if err := confirmWrite("reconcile", append(mcpPaths, skillPaths...), yes); err != nil {
					return err
				}
			}

			pendingRemovals := 0
			for _, a := range adapters {
				removed, err := reconcileAdapter(ctx, s, a, scope, subs, catalog, dryRun, apply)
				if err != nil {
					fmt.Printf("  %s: %v\n", a.Kind(), err)
				}
				pendingRemovals += removed
			}
			if pendingRemovals > 0 && !dryRun && !apply {
				fmt.Printf(
					"\n%d entry/entries would be removed. Re-run with --apply to confirm, "+
						"or kai install them locally if they were hand-added.\n",
					pendingRemovals,
				)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Print actions without applying them")
	cmd.Flags().BoolVar(&apply, "apply", false,
		"Confirm destructive removals. Required when sync would remove managed entries the user hasn't subscribed to.")
	cmd.Flags().StringVar(&scopeFlag, "scope", "project",
		"Scope to reconcile: project (default) or user. project falls back to user when cwd is not in a git repo.")
	cmd.Flags().BoolVar(&yes, "yes", false,
		"Skip the project-scope confirmation prompt. Required when stdin is not a terminal.")
	cmd.Flags().BoolVar(&force, "force", false,
		"Override recoverable preflight failures (e.g. reconcile Codex < 0.23.0 project-scope config).")
	return cmd
}

// catalogIndex maps "<kind>/<ns>/<name>" -> latest published semver. Used to
// (a) flag entries whose package vanished and (b) figure out which version
// to install for a fresh subscription.
type catalogIndex map[string]string

func loadCatalogIndex(ctx context.Context, api *client.Client) (catalogIndex, error) {
	idx := catalogIndex{}
	for _, kind := range []string{"mcp", "skill"} {
		pkgs, err := api.ListPackages(ctx, kind, "")
		if err != nil {
			return nil, err
		}
		for _, p := range pkgs {
			idx[p.Kind+"/"+p.Namespace+"/"+p.Name] = p.LatestVer
		}
	}
	return idx, nil
}

// desiredEntry describes one item we WANT installed for a particular
// adapter. Materialized from the user's subscription list after expanding
// "any" against the detected IDE set.
type desiredEntry struct {
	kind, ns, name, semver string
}

func (d desiredEntry) ref() string { return d.kind + "/" + d.ns + "/" + d.name }

// desiredFor returns the slice of desiredEntry items the given adapter
// should be hosting after reconciliation.
func desiredFor(a ide.Adapter, subs []client.Subscription) []desiredEntry {
	kindStr := string(a.Kind())
	out := []desiredEntry{}
	seen := map[string]bool{}
	for _, sub := range subs {
		if sub.IDE != "any" && sub.IDE != kindStr {
			continue
		}
		key := sub.Kind + "/" + sub.Namespace + "/" + sub.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, desiredEntry{
			kind: sub.Kind, ns: sub.Namespace, name: sub.Name, semver: sub.LatestVer,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ref() < out[j].ref() })
	return out
}

// reconcileAdapter installs missing subscriptions and removes managed
// entries that are no longer subscribed.
//
// When `apply` is false and `dryRun` is false (default invocation),
// removals are reported as "would remove" rather than executed; the
// caller sums these into the run-wide pendingRemovals counter so we can
// nudge the user to re-run with --apply. Installs always proceed —
// they're additive and can't surprise the user.
//
// Returns the number of pending (not-actually-executed) removals so the
// caller can decide whether to print the --apply nudge.
func reconcileAdapter(
	ctx context.Context,
	s *runtimeState,
	a ide.Adapter,
	scope ide.Scope,
	subs []client.Subscription,
	catalog catalogIndex,
	dryRun bool,
	apply bool,
) (int, error) {
	desired := desiredFor(a, subs)
	desiredMCP := map[string]desiredEntry{}   // key: "<ns>-<name>" (matches IDE entry key)
	desiredSkill := map[string]desiredEntry{} // key: "<ns>/<name>"
	for _, d := range desired {
		switch d.kind {
		case "mcp":
			desiredMCP[d.ns+"-"+d.name] = d
		case "skill":
			desiredSkill[d.ns+"/"+d.name] = d
		}
	}

	mcpManaged, err := a.ListManaged(scope)
	if err != nil {
		return 0, fmt.Errorf("list managed mcps: %w", err)
	}

	skillRoot, skillSupport, _ := a.SkillRoot(scope)
	var skillManaged []string
	if skillRoot != "" && skillSupport != ide.SupportNone {
		skillManaged, err = skill.ListManaged(skillRoot)
		if err != nil {
			return 0, fmt.Errorf("list managed skills: %w", err)
		}
	}

	fmt.Printf("  %s:\n", a.Kind())

	// 1. Install missing MCP subscriptions.
	for key, d := range desiredMCP {
		if containsString(mcpManaged, key) {
			fmt.Printf("    mcp %s -> ok\n", d.ref())
			continue
		}
		if _, ok := catalog[d.ref()]; !ok {
			fmt.Printf("    mcp %s -> SKIP (not in catalog)\n", d.ref())
			continue
		}
		if dryRun {
			fmt.Printf("    mcp %s -> would install\n", d.ref())
			continue
		}
		if err := installMCPForAdapter(ctx, s, a, scope, d); err != nil {
			fmt.Printf("    mcp %s -> error %v\n", d.ref(), err)
			continue
		}
		fmt.Printf("    mcp %s -> installed\n", d.ref())
	}

	// 2. Install missing skill subscriptions.
	for key, d := range desiredSkill {
		if containsString(skillManaged, key) {
			fmt.Printf("    skill %s -> ok\n", d.ref())
			continue
		}
		if skillRoot == "" || skillSupport == ide.SupportNone {
			fmt.Printf("    skill %s -> SKIP (adapter has no skill root at scope %s)\n", d.ref(), scope)
			continue
		}
		if _, ok := catalog[d.ref()]; !ok {
			fmt.Printf("    skill %s -> SKIP (not in catalog)\n", d.ref())
			continue
		}
		if dryRun {
			fmt.Printf("    skill %s -> would install\n", d.ref())
			continue
		}
		if err := installSkillForAdapter(ctx, s, a, scope, d); err != nil {
			fmt.Printf("    skill %s -> error %v\n", d.ref(), err)
			continue
		}
		fmt.Printf("    skill %s -> installed\n", d.ref())
	}

	pendingRemovals := 0

	// 3. Remove managed MCPs not in the desired set, OR whose package
	//    vanished from the catalog. Gated behind --apply (or --dry-run
	//    preview) so a fresh sync doesn't silently nuke hand-installed
	//    packages.
	for _, n := range mcpManaged {
		if _, want := desiredMCP[n]; want {
			continue
		}
		// Try to figure out the original ns/name to look up the catalog.
		// Managed entries are named "<ns>-<name>", and namespace slugs are
		// hyphen-free in our seed data; if the split is ambiguous we err on
		// the side of removing only when the user is unsubscribed.
		reason := "not subscribed"
		if catalogContainsMCPManagedName(catalog, n) {
			// package still exists; user simply isn't subscribed
		} else {
			reason = "vanished from catalog"
		}
		if dryRun || !apply {
			fmt.Printf("    mcp %s -> would remove (%s)\n", n, reason)
			pendingRemovals++
			continue
		}
		if _, err := a.RemoveServer(scope, n); err != nil {
			fmt.Printf("    mcp %s -> error %v\n", n, err)
			continue
		}
		fmt.Printf("    mcp %s -> removed (%s)\n", n, reason)
	}

	// 4. Remove managed skills not in the desired set.
	for _, n := range skillManaged {
		if _, want := desiredSkill[n]; want {
			continue
		}
		parts := strings.SplitN(n, "/", 2)
		if len(parts) != 2 {
			continue
		}
		if dryRun || !apply {
			fmt.Printf("    skill %s -> would remove (not subscribed)\n", n)
			pendingRemovals++
			continue
		}
		if _, err := skill.Uninstall(skillRoot, parts[0], parts[1]); err != nil {
			fmt.Printf("    skill %s -> error %v\n", n, err)
			continue
		}
		fmt.Printf("    skill %s -> removed (not subscribed)\n", n)
	}
	return pendingRemovals, nil
}

// installMCPForAdapter is sync's per-adapter install path: fetches the
// version manifest and asks the adapter to set its server entry. It does
// NOT mint an install token (sync runs frequently; we keep audit volume
// down). For Skills we still mint a token because the artifact bytes flow
// through portal-api.
func installMCPForAdapter(ctx context.Context, s *runtimeState, a ide.Adapter, scope ide.Scope, d desiredEntry) error {
	semver := d.semver
	if semver == "" {
		return errors.New("no published version")
	}
	ver, err := s.api.GetVersion(ctx, d.kind, d.ns, d.name, semver)
	if err != nil {
		return err
	}
	spec, err := manifestToServerSpec(ver.Manifest)
	if err != nil {
		return err
	}
	spec.Source = fmt.Sprintf("registry/%s/%s/%s@%s", d.kind, d.ns, d.name, semver)
	if err := a.SetServer(scope, d.ns+"-"+d.name, spec); err != nil {
		return err
	}
	// Telemetry, fire-and-forget — same fields as the install.go path so
	// the install_events table is uniform across surfaces.
	s.api.ReportInstallEvent(ctx, client.InstallEventReport{
		Kind: d.kind, Namespace: d.ns, Name: d.name, Semver: semver,
		IDE: string(a.Kind()), Scope: string(scope), Source: "sync",
	})
	return nil
}

func installSkillForAdapter(ctx context.Context, s *runtimeState, a ide.Adapter, scope ide.Scope, d desiredEntry) error {
	semver := d.semver
	if semver == "" {
		return errors.New("no published version")
	}
	root, support, err := a.SkillRoot(scope)
	if err != nil || root == "" || support == ide.SupportNone {
		return errors.New("adapter has no skill root at this scope")
	}
	ver, err := s.api.GetVersion(ctx, d.kind, d.ns, d.name, semver)
	if err != nil {
		return err
	}
	inst := skill.NewInstaller(s.api, s.cfg.RegistryURL)
	if _, err := inst.Install(ctx, skill.Ref{
		Kind: d.kind, Namespace: d.ns, Name: d.name, Semver: semver,
	}, ver.ArtifactSHA, []string{root}); err != nil {
		return err
	}
	s.api.ReportInstallEvent(ctx, client.InstallEventReport{
		Kind: d.kind, Namespace: d.ns, Name: d.name, Semver: semver,
		IDE: string(a.Kind()), Scope: string(scope), Source: "sync",
	})
	return nil
}

func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// catalogContainsMCPManagedName checks whether any MCP package in the
// catalog matches a managed-entry key formatted as "<ns>-<name>". Because
// hyphens are valid in `name`, we test every plausible split.
func catalogContainsMCPManagedName(catalog catalogIndex, key string) bool {
	parts := strings.Split(key, "-")
	for i := 1; i < len(parts); i++ {
		ns := strings.Join(parts[:i], "-")
		name := strings.Join(parts[i:], "-")
		if _, ok := catalog["mcp/"+ns+"/"+name]; ok {
			return true
		}
	}
	return false
}
