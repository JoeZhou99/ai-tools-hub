package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	defaultVersionURL  = "https://test-cdn-frontend.ksher.cn/tools/kai/latest/VERSION"
	defaultInstallURL  = "https://test-cdn-frontend.ksher.cn/tools/kai/install.sh"
	upgradeCacheTTL    = 24 * time.Hour
	upgradeHTTPTimeout = 800 * time.Millisecond
	upgradeWaitMax     = 300 * time.Millisecond
)

type upgradeCache struct {
	LastChecked   time.Time `json:"last_checked"`
	LatestVersion string    `json:"latest_version"`
}

// startUpgradeCheck returns a channel that will yield the latest known kai
// version (or "" if unknown). When the on-disk cache is fresh we resolve
// synchronously; when it's stale we fire a background goroutine so the
// command itself never blocks on the network. Execute() drains the channel
// with a short grace period after the command runs.
func startUpgradeCheck() <-chan string {
	ch := make(chan string, 1)

	if skipUpgradeCheck() {
		ch <- ""
		return ch
	}

	if cache, err := readUpgradeCache(); err == nil && cache != nil &&
		time.Since(cache.LastChecked) < upgradeCacheTTL {
		ch <- cache.LatestVersion
		return ch
	}

	go func() {
		ver, err := fetchLatestVersion()
		if err != nil || ver == "" {
			ch <- ""
			return
		}
		_ = writeUpgradeCache(&upgradeCache{
			LastChecked:   time.Now(),
			LatestVersion: ver,
		})
		ch <- ver
	}()

	return ch
}

func skipUpgradeCheck() bool {
	if os.Getenv("KAI_NO_UPGRADE_CHECK") != "" {
		return true
	}
	if os.Getenv("CI") != "" {
		return true
	}
	fi, err := os.Stderr.Stat()
	if err == nil && (fi.Mode()&os.ModeCharDevice) == 0 {
		return true
	}
	return false
}

func fetchLatestVersion() (string, error) {
	url := os.Getenv("KAI_VERSION_URL")
	if url == "" {
		url = defaultVersionURL
	}
	ctx, cancel := context.WithTimeout(context.Background(), upgradeHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func upgradeCachePath() (string, error) {
	if v := os.Getenv("KAI_UPGRADE_CACHE"); v != "" {
		return v, nil
	}
	var dir string
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	} else {
		d, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = d
	}
	return filepath.Join(dir, "kai", "upgrade-check.json"), nil
}

func readUpgradeCache() (*upgradeCache, error) {
	path, err := upgradeCachePath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c upgradeCache
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func writeUpgradeCache(c *upgradeCache) error {
	path, err := upgradeCachePath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func printUpgradeHint(ch <-chan string) {
	var latest string
	select {
	case v := <-ch:
		latest = v
	case <-time.After(upgradeWaitMax):
		return
	}
	if !isNewer(latest, Version) {
		return
	}
	installURL := os.Getenv("KAI_INSTALL_URL")
	if installURL == "" {
		installURL = defaultInstallURL
	}
	fmt.Fprintf(os.Stderr,
		"\nkai %s is available (current: %s)\n  curl -fsSL %s | bash\n",
		latest, Version, installURL)
}

// isNewer reports whether latest is strictly newer than current. Both are
// expected to look like "v1.2.3"; pre-release and build suffixes are dropped
// before comparison. When either string is unparseable we return false —
// silently skipping the hint is better than nagging on garbage input.
func isNewer(latest, current string) bool {
	if latest == "" || current == "" || current == "dev" {
		return false
	}
	l := parseVer(latest)
	c := parseVer(current)
	if l == nil || c == nil {
		return false
	}
	for i := 0; i < 3; i++ {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func parseVer(v string) []int {
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil
	}
	out := make([]int, 3)
	for i, p := range parts {
		n := 0
		if p == "" {
			return nil
		}
		for _, ch := range p {
			if ch < '0' || ch > '9' {
				return nil
			}
			n = n*10 + int(ch-'0')
		}
		out[i] = n
	}
	return out
}
