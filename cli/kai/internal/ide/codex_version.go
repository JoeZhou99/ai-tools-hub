package ide

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// minCodexVersionForProjectScope is the lowest Codex CLI version we'll let
// touch project-scope config. 0.23.0 is the release that fixed the
// `.env` + CODEX_HOME redirect CVE (Check Point Research, 2025-08).
var minCodexVersionForProjectScope = semver{0, 23, 0}

// codexVersionFromCmd is a seam for tests; production callers leave it nil
// and we shell out to `codex --version`.
var codexVersionFromCmd func() (string, error)

// versionRegex matches the first MAJOR.MINOR.PATCH triplet in a string. We
// don't care where it sits in the output — older Codex prints `codex-cli
// 0.27.1` and newer prints just `0.27.1`. Pre-release suffixes (`-rc.1`) are
// ignored on purpose: rc builds of a fixed version are still fixed.
var versionRegex = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

type semver struct {
	major, minor, patch int
}

func (a semver) lt(b semver) bool {
	if a.major != b.major {
		return a.major < b.major
	}
	if a.minor != b.minor {
		return a.minor < b.minor
	}
	return a.patch < b.patch
}

func (a semver) String() string {
	return fmt.Sprintf("%d.%d.%d", a.major, a.minor, a.patch)
}

func parseSemver(s string) (semver, error) {
	m := versionRegex.FindStringSubmatch(s)
	if m == nil {
		return semver{}, fmt.Errorf("no MAJOR.MINOR.PATCH in %q", s)
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	pat, _ := strconv.Atoi(m[3])
	return semver{maj, min, pat}, nil
}

// codexInstalledVersion shells out to `codex --version` and parses the
// resulting MAJOR.MINOR.PATCH. Returns the zero semver (and a non-nil error)
// when `codex` is not on PATH; the caller treats a missing binary as a
// non-blocking signal (we can't enforce a version we can't check).
func codexInstalledVersion() (semver, error) {
	getOutput := codexVersionFromCmd
	if getOutput == nil {
		getOutput = func() (string, error) {
			out, err := exec.Command("codex", "--version").CombinedOutput()
			return string(out), err
		}
	}
	out, err := getOutput()
	if err != nil {
		return semver{}, fmt.Errorf("run codex --version: %w", err)
	}
	return parseSemver(strings.TrimSpace(out))
}
