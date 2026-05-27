package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/org/ai-tools-hub/cli/kai/internal/ide"
	"github.com/org/ai-tools-hub/cli/kai/internal/skill"
)

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Diagnose CLI configuration, registry connectivity, and IDE state",
		RunE: func(c *cobra.Command, _ []string) error {
			s := stateFromCmd(c)
			fmt.Println("Registry:")
			fmt.Printf("  url: %s\n", s.cfg.RegistryURL)
			if s.cfg.LoggedIn() {
				fmt.Printf("  identity: %s (expires %s)\n", s.cfg.Email, s.cfg.ExpiresAt.Format("2006-01-02 15:04"))
			} else {
				fmt.Println("  identity: (not logged in)")
			}

			// Probe /healthz.
			fmt.Print("  healthz: ")
			if _, err := s.api.ListPackages(c.Context(), "", ""); err != nil {
				fmt.Printf("FAIL — %v\n", err)
			} else {
				fmt.Println("ok")
			}

			adapters := ide.AdaptersFor(nil)
			fmt.Println("\nIDEs:")
			for _, a := range adapters {
				fmt.Printf("  %s:\n", a.Kind())
				fmt.Printf("    detected: %t\n", a.Detect())
				if a.Kind() == ide.KindCodex {
					reportCodexSkillsFlag()
				}
				reportScope(a, ide.ScopeUser)
				reportScope(a, ide.ScopeProject)
			}

			// Skill drift: a single Skill bundle is materialized in each
			// client's native directory (.claude/skills/, .cursor/skills/,
			// .codex|.agents/skills/). If kai install ran successfully each
			// copy carries the same artifact_sha. If a copy was hand-edited,
			// or one adapter was skipped mid-install (e.g. Codex preflight
			// failed without --force), the shas diverge and the user is
			// looking at three different definitions of the same skill.
			fmt.Println("\nSkill drift:")
			reportSkillDrift(adapters, ide.ScopeUser)
			reportSkillDrift(adapters, ide.ScopeProject)
			return nil
		},
	}
}

// reportCodexSkillsFlag prints the user's persisted `[features].skills` state
// from ~/.codex/config.toml. We surface this in doctor because kai writes
// SKILL.md files Codex will silently ignore when the flag is off, which is a
// debugging dead-end users could spend an hour on otherwise.
func reportCodexSkillsFlag() {
	switch ide.ReadCodexSkillsFlag() {
	case ide.CodexSkillsExplicitlyDisabled:
		fmt.Println("    skills flag: DISABLED in ~/.codex/config.toml — kai-written SKILL.md will not load. Run `codex features enable skills` to fix.")
	case ide.CodexSkillsExplicitlyEnabled:
		fmt.Println("    skills flag: enabled in ~/.codex/config.toml")
	case ide.CodexSkillsDefaultEnabled:
		fmt.Println("    skills flag: enabled (default — no [features].skills key in config)")
	default:
		fmt.Println("    skills flag: unknown (could not read ~/.codex/config.toml)")
	}
}

// reportScope prints the MCP config path, the skill root, and the names kai
// manages at the given scope. We skip the scope cleanly when ScopeProject is
// requested outside a git repo (printing a single line rather than an error).
func reportScope(a ide.Adapter, scope ide.Scope) {
	fmt.Printf("    [%s]\n", scope)
	mcpPath, err := a.MCPConfigPath(scope)
	if err != nil {
		if errors.Is(err, ide.ErrNoProject) {
			fmt.Println("      mcp config: (not in a git repo — project scope skipped)")
			return
		}
		fmt.Printf("      mcp config: ERROR %v\n", err)
		return
	}
	fmt.Printf("      mcp config: %s\n", mcpPath)
	names, err := a.ListManaged(scope)
	if err != nil {
		fmt.Printf("      managed:    ERROR %v\n", err)
	} else if len(names) == 0 {
		fmt.Println("      managed:    (none)")
	} else {
		fmt.Printf("      managed:    %v\n", names)
	}
	skillRoot, support, err := a.SkillRoot(scope)
	if err != nil {
		if errors.Is(err, ide.ErrNoProject) {
			return
		}
		fmt.Printf("      skills:     ERROR %v\n", err)
		return
	}
	switch support {
	case ide.SupportNone:
		fmt.Println("      skills:     (not supported at this scope)")
	case ide.SupportExperimental:
		fmt.Printf("      skills:     %s (experimental upstream — see `skills flag` row for activation status)\n", skillRoot)
	default:
		fmt.Printf("      skills:     %s\n", skillRoot)
	}
}

// skillInstance is a single (kind, marker) record for one materialized
// Skill bundle. drift comparison happens across instances sharing a ref.
type skillInstance struct {
	kind   ide.Kind
	marker *skill.Marker
}

// driftEntry describes one skill whose copies disagree across adapters.
// Ordered for stable output: instances are sorted by ide.Kind.
type driftEntry struct {
	ref       string
	instances []skillInstance
}

// computeDrift walks every adapter's skill root at the given scope, groups
// the kai-managed bundles by "<ns>/<name>", and returns the entries whose
// artifact_sha differs across instances. Pulled out of reportSkillDrift so
// tests can exercise the comparison logic without printing or stubbing
// stdout.
//
// noProject is true when at least one adapter returned ErrNoProject; the
// caller usually only checks it when scope is ScopeProject (to print the
// "not in a git repo" line) and ignores it otherwise.
//
// Any read errors against individual skill roots are collected into ioErrs
// so the caller can surface them without aborting the whole report.
func computeDrift(adapters []ide.Adapter, scope ide.Scope) (entries []driftEntry, totalInstalled int, noProject bool, ioErrs []error) {
	instances := map[string][]skillInstance{}
	for _, a := range adapters {
		root, support, err := a.SkillRoot(scope)
		if err != nil {
			if errors.Is(err, ide.ErrNoProject) {
				noProject = true
				continue
			}
			ioErrs = append(ioErrs, fmt.Errorf("%s skill root: %w", a.Kind(), err))
			continue
		}
		if support == ide.SupportNone || root == "" {
			continue
		}
		refs, err := skill.ListManaged(root)
		if err != nil {
			ioErrs = append(ioErrs, fmt.Errorf("%s list managed: %w", a.Kind(), err))
			continue
		}
		for _, ref := range refs {
			parts := strings.SplitN(ref, "/", 2)
			if len(parts) != 2 {
				continue
			}
			// On-disk layout is flat `<root>/<ns>-<name>/`; ListManaged
			// returns the "<ns>/<name>" form so we reassemble the dir name
			// here. See skill.leafName (cli/kai/internal/skill/skill.go).
			leaf := filepath.Join(root, parts[0]+"-"+parts[1])
			m, err := skill.ReadMarker(leaf)
			if err != nil {
				ioErrs = append(ioErrs, fmt.Errorf("%s/%s marker: %w", a.Kind(), ref, err))
				continue
			}
			instances[ref] = append(instances[ref], skillInstance{a.Kind(), m})
			totalInstalled++
		}
	}

	refs := make([]string, 0, len(instances))
	for ref := range instances {
		refs = append(refs, ref)
	}
	sort.Strings(refs)

	for _, ref := range refs {
		insts := instances[ref]
		if len(insts) < 2 {
			continue
		}
		sort.Slice(insts, func(i, j int) bool { return insts[i].kind < insts[j].kind })
		baseline := insts[0].marker.ArtifactSHA
		mismatch := false
		for _, in := range insts[1:] {
			if in.marker.ArtifactSHA != baseline {
				mismatch = true
				break
			}
		}
		if mismatch {
			entries = append(entries, driftEntry{ref: ref, instances: insts})
		}
	}
	return entries, totalInstalled, noProject, ioErrs
}

// reportSkillDrift is the doctor-facing printer; the comparison itself lives
// in computeDrift so it can be unit-tested without touching stdout.
func reportSkillDrift(adapters []ide.Adapter, scope ide.Scope) {
	entries, totalInstalled, noProject, ioErrs := computeDrift(adapters, scope)

	for _, e := range ioErrs {
		fmt.Printf("  [%s] %v\n", scope, e)
	}

	if noProject && scope == ide.ScopeProject {
		fmt.Printf("  [%s]: (not in a git repo — skipped)\n", scope)
		return
	}
	if totalInstalled == 0 {
		fmt.Printf("  [%s]: (no kai-managed skills found)\n", scope)
		return
	}
	if len(entries) == 0 {
		fmt.Printf("  [%s]: ok (no drift)\n", scope)
		return
	}
	for _, e := range entries {
		fmt.Printf("  [%s] %s: DRIFT across %d copies\n", scope, e.ref, len(e.instances))
		for _, in := range e.instances {
			fmt.Printf("      %-8s %s @ %s\n", in.kind, in.marker.Semver, shortSHA(in.marker.ArtifactSHA))
		}
		fmt.Printf("      fix: kai install skill/%s --scope %s --yes\n", e.ref, scope)
	}
}

// shortSHA returns the first 12 hex chars of a sha256 for compact display.
// Empty input renders as "(no sha)" — placeholder markers exist for skills
// installed before artifact_sha was wired through.
func shortSHA(s string) string {
	if s == "" {
		return "(no sha)"
	}
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
