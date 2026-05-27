// Package version is populated at build time via -ldflags. Each binary
// imports this and surfaces it through `--version` and `/healthz`.
package version

var (
	// Version is the semver tag (e.g. "v0.1.0"). "dev" when unset.
	Version = "dev"

	// Commit is the git commit short SHA. "unknown" when unset.
	Commit = "unknown"

	// BuildDate is the RFC3339 build timestamp. "unknown" when unset.
	BuildDate = "unknown"
)

type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
}

func Get() Info {
	return Info{Version: Version, Commit: Commit, BuildDate: BuildDate}
}
