package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/org/ai-tools-hub/cli/kai/internal/client"
	"github.com/org/ai-tools-hub/cli/kai/internal/ide"
	"github.com/org/ai-tools-hub/cli/kai/internal/skill"
	commonmanifest "github.com/org/ai-tools-hub/packages/go-common/manifest"
)

// ref grammar: <kind>/<namespace>/<name>[@<semver>]
type pkgRef struct {
	Kind, Ns, Name, Semver string
}

func parseRef(s string) (*pkgRef, error) {
	r := &pkgRef{}
	at := strings.SplitN(s, "@", 2)
	if len(at) == 2 {
		r.Semver = at[1]
	}
	parts := strings.Split(at[0], "/")
	if len(parts) != 3 {
		return nil, fmt.Errorf("ref must be <kind>/<namespace>/<name>[@<semver>]: %q", s)
	}
	r.Kind, r.Ns, r.Name = parts[0], parts[1], parts[2]
	if r.Kind != "mcp" && r.Kind != "skill" {
		return nil, fmt.Errorf("kind must be 'mcp' or 'skill', got %q", r.Kind)
	}
	return r, nil
}

func newInstallCmd() *cobra.Command {
	var ideFlag []string
	var varFlag []string
	var noVerify bool
	var scopeFlag string
	var yes bool
	var force bool
	cmd := &cobra.Command{
		Use:   "install <ref>",
		Short: "Install an MCP/Skill into the chosen IDEs",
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
			vars, err := parseVarFlags(varFlag)
			if err != nil {
				return err
			}
			scope, err := resolveScope(scopeFlag)
			if err != nil {
				return err
			}
			ctx := c.Context()

			// 1. Fetch package + version manifest.
			pkg, err := s.api.GetPackage(ctx, ref.Kind, ref.Ns, ref.Name)
			if err != nil {
				return fmt.Errorf("get package: %w", err)
			}
			semver := ref.Semver
			if semver == "" {
				semver = pkg.LatestVer
			}
			if semver == "" {
				return errors.New("package has no published versions")
			}
			ver, err := s.api.GetVersion(ctx, ref.Kind, ref.Ns, ref.Name, semver)
			if err != nil {
				return fmt.Errorf("get version: %w", err)
			}

			kinds := parseIDEFlags(ideFlag)
			adapters := ide.AdaptersFor(kinds)
			if len(adapters) == 0 {
				return errors.New("no IDE adapters selected")
			}

			// Preflight runs before any write so a Codex CVE warning can
			// stop a project-scope install before the prompt — there's no
			// point in asking the user to confirm a write we're going to
			// refuse.
			recoverable, err := runPreflight(adapters, scope)
			if err != nil {
				return err
			}
			adapters, err = handlePreflight(adapters, recoverable, force)
			if err != nil {
				return err
			}

			// Project-scope writes modify files inside the user's repo, so
			// we surface the path list and ask for confirmation. User-scope
			// touches ~/ only and follows the existing silent behavior.
			if scope == ide.ScopeProject {
				paths, err := plannedPaths(adapters, scope, ref.Kind)
				if err != nil {
					return err
				}
				if err := confirmWrite("install into", paths, yes); err != nil {
					return err
				}
			}

			// Skills follow a different code path than MCPs: instead of
			// editing a config file we materialize a directory tree under
			// the IDE's skills root.
			if ref.Kind == "skill" {
				return installSkill(ctx, s, ref, semver, ver.ArtifactSHA, adapters, scope, noVerify)
			}
			return installMCP(ctx, s, ref, semver, ver.Manifest, ver.ArtifactSHA, adapters, scope, vars, noVerify)
		},
	}
	cmd.Flags().StringSliceVar(&ideFlag, "ide", []string{"cursor", "codex", "claude"},
		"IDE targets (comma-separated): cursor, codex, claude")
	cmd.Flags().StringArrayVar(&varFlag, "var", nil,
		"Substitute manifest placeholders, e.g. --var WORKSPACE=/path. Repeatable.")
	cmd.Flags().BoolVar(&noVerify, "no-verify", false,
		"Skip artifact / manifest sha256 verification (NOT recommended; use only when the registry is known to ship placeholder shas).")
	cmd.Flags().StringVar(&scopeFlag, "scope", "project",
		"Install scope: project (in-repo, team-shared, default) or user (~/, machine-wide). project falls back to user when cwd is not in a git repo.")
	cmd.Flags().BoolVar(&yes, "yes", false,
		"Skip the project-scope write confirmation prompt. Required when stdin is not a terminal.")
	cmd.Flags().BoolVar(&force, "force", false,
		"Override recoverable preflight failures (e.g. write project-scope MCP into Codex < 0.23.0 despite the known CVE).")
	return cmd
}

// plannedPaths collects every on-disk path a command will touch at the given
// scope/kind. Used by install/uninstall/sync to show the user what they're
// about to change before any write happens.
func plannedPaths(adapters []ide.Adapter, scope ide.Scope, refKind string) ([]string, error) {
	var paths []string
	for _, a := range adapters {
		switch refKind {
		case "mcp":
			p, err := a.MCPConfigPath(scope)
			if err != nil {
				return nil, fmt.Errorf("%s mcp path: %w", a.Kind(), err)
			}
			paths = append(paths, p)
		case "skill":
			p, support, err := a.SkillRoot(scope)
			if err != nil {
				return nil, fmt.Errorf("%s skill root: %w", a.Kind(), err)
			}
			if support == ide.SupportNone || p == "" {
				continue
			}
			paths = append(paths, p+string(os.PathSeparator))
		}
	}
	return paths, nil
}

// runPreflight calls Preflight on every adapter and groups the results. Known
// recoverable failures (currently only ErrCodexVersionTooOld) are returned
// separately so the caller can decide whether --force is allowed to override
// them. Any other error is fatal.
func runPreflight(adapters []ide.Adapter, scope ide.Scope) (recoverable map[ide.Kind]error, fatal error) {
	recoverable = map[ide.Kind]error{}
	for _, a := range adapters {
		if err := a.Preflight(scope); err != nil {
			if errors.Is(err, ide.ErrCodexVersionTooOld) {
				recoverable[a.Kind()] = err
				continue
			}
			return nil, fmt.Errorf("%s preflight: %w", a.Kind(), err)
		}
	}
	return recoverable, nil
}

// handlePreflight prints recoverable preflight failures and decides whether
// to abort. With --force, the caller may proceed and we filter the failing
// adapters out of the working set. Without --force, the first recoverable
// failure aborts the whole command.
func handlePreflight(adapters []ide.Adapter, recoverable map[ide.Kind]error, force bool) ([]ide.Adapter, error) {
	if len(recoverable) == 0 {
		return adapters, nil
	}
	for kind, err := range recoverable {
		if force {
			fmt.Printf("warning: %s preflight failed: %v — proceeding because --force was passed\n", kind, err)
		} else {
			fmt.Printf("error: %s preflight failed: %v\n", kind, err)
		}
	}
	if !force {
		return nil, errors.New("preflight failed; re-run with --force to override at your own risk")
	}
	// With --force, keep every adapter, including the failing ones.
	return adapters, nil
}

// resolveScope parses the --scope flag and applies the documented fallback:
// when the user asks for ScopeProject but cwd is not a git repo, we silently
// degrade to ScopeUser and print a notice on the caller's behalf. The notice
// is printed here (not in the adapter) so it happens once per command, not
// once per adapter.
func resolveScope(flag string) (ide.Scope, error) {
	switch flag {
	case "user":
		return ide.ScopeUser, nil
	case "project", "":
		// Probe gitRoot via any adapter's project path; if it errors with
		// ErrNoProject we fall back to user scope. We do this once up front
		// so all three adapters see the same scope.
		if _, err := ide.AdaptersFor([]ide.Kind{ide.KindClaude})[0].MCPConfigPath(ide.ScopeProject); err != nil {
			if errors.Is(err, ide.ErrNoProject) {
				fmt.Println("note: cwd is not in a git repository, installing at --scope user")
				return ide.ScopeUser, nil
			}
			return "", err
		}
		return ide.ScopeProject, nil
	default:
		return "", fmt.Errorf("invalid --scope %q (must be 'user' or 'project')", flag)
	}
}

func installMCP(
	ctx context.Context,
	s *runtimeState,
	ref *pkgRef,
	semver string,
	manifest json.RawMessage,
	wantSHA string,
	adapters []ide.Adapter,
	scope ide.Scope,
	vars map[string]string,
	noVerify bool,
) error {
	// MCP manifests don't have a separate artifact archive — the manifest
	// JSON itself is the integrity-relevant payload (it's what gets executed,
	// via runtime.command/args). So we sha-verify the manifest bytes against
	// the registry's recorded sha and fail-fast on mismatch. Placeholder
	// shas (e.g. seed rows that haven't been mirrored by publish-pipeline)
	// will not match a real sha256 and so are correctly rejected.
	if !noVerify {
		if err := verifyManifestSHA(manifest, wantSHA); err != nil {
			return fmt.Errorf("%w (re-run with --no-verify to bypass)", err)
		}
	}

	// Mint an install token. For stdio mcps the token isn't strictly
	// required — the manifest is enough — but issuing one keeps the audit
	// trail uniform with the skill path.
	if _, err := s.api.CreateInstallToken(ctx, client.InstallTokenReq{
		Kind: ref.Kind, Ns: ref.Ns, Name: ref.Name, Semver: semver,
	}); err != nil {
		return fmt.Errorf("install token: %w", err)
	}
	spec, err := manifestToServerSpec(manifest)
	if err != nil {
		return fmt.Errorf("invalid manifest: %w", err)
	}
	declared := extractDeclaredVars(manifest)
	newArgs, newEnv, missing := expandPlaceholders(spec.Args, spec.Env, vars, declared)
	if len(missing) > 0 {
		refStr := fmt.Sprintf("%s/%s/%s@%s", ref.Kind, ref.Ns, ref.Name, semver)
		return errors.New(formatMissing(refStr, missing))
	}
	spec.Args, spec.Env = newArgs, newEnv
	spec.Source = fmt.Sprintf("registry/%s/%s/%s@%s", ref.Kind, ref.Ns, ref.Name, semver)
	name := ref.Ns + "-" + ref.Name
	for _, a := range adapters {
		if err := a.SetServer(scope, name, spec); err != nil {
			fmt.Printf("  %s: %v\n", a.Kind(), err)
			continue
		}
		path, _ := a.MCPConfigPath(scope)
		fmt.Printf("  %s: registered %q in %s\n", a.Kind(), name, path)
		// Best-effort install-events telemetry. Reports happen per-IDE
		// because that's the granularity users actually care about
		// ("how many people use this in Cursor?"). Fire-and-forget — a
		// portal-api blip must not make a successful install look broken.
		s.api.ReportInstallEvent(ctx, client.InstallEventReport{
			Kind: ref.Kind, Namespace: ref.Ns, Name: ref.Name, Semver: semver,
			IDE: string(a.Kind()), Scope: string(scope), Source: "install",
		})
	}
	return nil
}

func installSkill(
	ctx context.Context,
	s *runtimeState,
	ref *pkgRef,
	semver, artifactSHA string,
	adapters []ide.Adapter,
	scope ide.Scope,
	noVerify bool,
) error {
	// Resolve every adapter that knows how to host skills into a concrete
	// filesystem root.
	var roots []string
	type rooted struct {
		kind    ide.Kind
		root    string
		support ide.SkillSupport
	}
	var rs []rooted
	for _, a := range adapters {
		root, support, err := a.SkillRoot(scope)
		if err != nil {
			fmt.Printf("  %s: %v\n", a.Kind(), err)
			continue
		}
		if support == ide.SupportNone || root == "" {
			fmt.Printf("  %s: skips skills (no skill root at scope %s)\n", a.Kind(), scope)
			continue
		}
		roots = append(roots, root)
		rs = append(rs, rooted{a.Kind(), root, support})
	}
	if len(roots) == 0 {
		return errors.New("no IDE adapters in this set support skills")
	}

	inst := skill.NewInstaller(s.api, s.cfg.RegistryURL)
	wantSHA := artifactSHA
	if noVerify {
		wantSHA = "" // skill.Install treats empty as "skip verify"
	}
	leaves, err := inst.Install(ctx, skill.Ref{
		Kind:      ref.Kind,
		Namespace: ref.Ns,
		Name:      ref.Name,
		Semver:    semver,
	}, wantSHA, roots)
	if err != nil {
		return err
	}
	// Pair each leaf back to its IDE for the user-facing log.
	for i, leaf := range leaves {
		fmt.Printf("  %s: extracted to %s\n", rs[i].kind, leaf)
		if rs[i].support == ide.SupportExperimental {
			fmt.Printf("    note: %s loads SKILL.md as an experimental feature; enable it with `%s --enable skills`\n", rs[i].kind, rs[i].kind)
		}
		s.api.ReportInstallEvent(ctx, client.InstallEventReport{
			Kind: ref.Kind, Namespace: ref.Ns, Name: ref.Name, Semver: semver,
			IDE: string(rs[i].kind), Scope: string(scope), Source: "install",
		})
	}
	return nil
}

func newUninstallCmd() *cobra.Command {
	var ideFlag []string
	var scopeFlag string
	var yes bool
	var force bool
	cmd := &cobra.Command{
		Use:   "uninstall <ref>",
		Short: "Remove a managed entry from the chosen IDEs",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			ref, err := parseRef(args[0])
			if err != nil {
				return err
			}
			scope, err := resolveScope(scopeFlag)
			if err != nil {
				return err
			}
			kinds := parseIDEFlags(ideFlag)
			adapters := ide.AdaptersFor(kinds)

			recoverable, err := runPreflight(adapters, scope)
			if err != nil {
				return err
			}
			adapters, err = handlePreflight(adapters, recoverable, force)
			if err != nil {
				return err
			}

			if scope == ide.ScopeProject {
				paths, err := plannedPaths(adapters, scope, ref.Kind)
				if err != nil {
					return err
				}
				if err := confirmWrite("remove entries from", paths, yes); err != nil {
					return err
				}
			}

			if ref.Kind == "skill" {
				for _, a := range adapters {
					root, support, err := a.SkillRoot(scope)
					if err != nil || support == ide.SupportNone || root == "" {
						fmt.Printf("  %s: skipped (no skill root at scope %s)\n", a.Kind(), scope)
						continue
					}
					removed, err := skill.Uninstall(root, ref.Ns, ref.Name)
					if err != nil {
						fmt.Printf("  %s: %v\n", a.Kind(), err)
						continue
					}
					if removed {
						fmt.Printf("  %s: removed skill %s/%s\n", a.Kind(), ref.Ns, ref.Name)
					} else {
						fmt.Printf("  %s: not managed (skip)\n", a.Kind())
					}
				}
				return nil
			}
			name := ref.Ns + "-" + ref.Name
			for _, a := range adapters {
				removed, err := a.RemoveServer(scope, name)
				if err != nil {
					fmt.Printf("  %s: %v\n", a.Kind(), err)
					continue
				}
				if removed {
					fmt.Printf("  %s: removed %q\n", a.Kind(), name)
				} else {
					fmt.Printf("  %s: not managed (skip)\n", a.Kind())
				}
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&ideFlag, "ide", []string{"cursor", "codex", "claude"}, "IDE targets")
	cmd.Flags().StringVar(&scopeFlag, "scope", "project",
		"Scope to uninstall from: project (default) or user. project falls back to user when cwd is not in a git repo.")
	cmd.Flags().BoolVar(&yes, "yes", false,
		"Skip the project-scope confirmation prompt. Required when stdin is not a terminal.")
	cmd.Flags().BoolVar(&force, "force", false,
		"Override recoverable preflight failures (e.g. operate on Codex < 0.23.0 project-scope config).")
	return cmd
}

func parseIDEFlags(flags []string) []ide.Kind {
	out := make([]ide.Kind, 0, len(flags))
	for _, f := range flags {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "cursor":
			out = append(out, ide.KindCursor)
		case "codex":
			out = append(out, ide.KindCodex)
		case "claude":
			out = append(out, ide.KindClaude)
		}
	}
	return out
}

// manifestToServerSpec extracts command/args/env from an MCP manifest. The
// canonical MCP server manifest shape is:
//
//	{ "name": "...", "version": "...",
//	  "runtime": { "type": "stdio", "command": "...", "args": [...], "env": {...} } }
//
// We accept both `runtime.{...}` and a flat `{ command, args, env }` shape.
func manifestToServerSpec(manifest json.RawMessage) (ide.ServerSpec, error) {
	var generic map[string]any
	if len(manifest) == 0 {
		return ide.ServerSpec{}, errors.New("empty manifest")
	}
	if err := json.Unmarshal(manifest, &generic); err != nil {
		return ide.ServerSpec{}, err
	}
	src := generic
	if rt, ok := generic["runtime"].(map[string]any); ok {
		src = rt
	}
	cmd, _ := src["command"].(string)
	if cmd == "" {
		return ide.ServerSpec{}, errors.New("manifest missing command")
	}
	spec := ide.ServerSpec{Command: cmd}
	if argsAny, ok := src["args"].([]any); ok {
		spec.Args = make([]string, 0, len(argsAny))
		for _, a := range argsAny {
			if s, ok := a.(string); ok {
				spec.Args = append(spec.Args, s)
			}
		}
	}
	if envAny, ok := src["env"].(map[string]any); ok {
		spec.Env = make(map[string]string, len(envAny))
		for k, v := range envAny {
			if s, ok := v.(string); ok {
				spec.Env[k] = s
			}
		}
	}
	return spec, nil
}

// verifyManifestSHA hashes the manifest in canonical form (delegated to
// packages/go-common/manifest so publisher and installer share one rule)
// and compares against wantSHA. An empty wantSHA is treated as "no integrity
// claim available" and is *rejected* — placeholder values like
// "pending-publish-pipeline-mirror" therefore fail too. Callers who want to
// allow that should use the --no-verify path.
func verifyManifestSHA(manifest json.RawMessage, wantSHA string) error {
	if wantSHA == "" {
		return errors.New("registry recorded no artifact_sha for this version — refusing to install")
	}
	got, err := commonmanifest.CanonicalSHA256(manifest)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, wantSHA) {
		return fmt.Errorf("manifest sha mismatch: registry says %s, computed %s", wantSHA, got)
	}
	return nil
}
