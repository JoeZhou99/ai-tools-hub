// Package config persists CLI state (current registry URL, current session
// token) under ~/.config/kai/. This is a deliberately simple,
// file-based store for M1; M2 swaps the token file for the OS keychain
// (zalando/go-keyring) without changing the rest of the CLI.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const (
	dirName  = "kai"
	fileName = "config.json"
)

type Config struct {
	RegistryURL string    `json:"registry_url"`
	Token       string    `json:"token,omitempty"`
	UserID      string    `json:"user_id,omitempty"`
	Email       string    `json:"email,omitempty"`
	ExpiresAt   time.Time `json:"expires_at,omitempty"`
}

// Load reads the user's CLI config. Missing file => zero-value Config (not an
// error). Other errors propagate.
func Load() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{}, nil
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &c, nil
}

func (c *Config) Save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if mkErr := os.MkdirAll(filepath.Dir(path), 0o700); mkErr != nil {
		return mkErr
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if wErr := os.WriteFile(tmp, b, 0o600); wErr != nil {
		return wErr
	}
	return os.Rename(tmp, path)
}

// LoggedIn reports whether the cached token is non-empty and not yet expired.
func (c *Config) LoggedIn() bool {
	return c.Token != "" && (c.ExpiresAt.IsZero() || time.Now().Before(c.ExpiresAt))
}

func configPath() (string, error) {
	if v := os.Getenv("KAI_CONFIG"); v != "" {
		return v, nil
	}
	dir, err := userConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, dirName, fileName), nil
}

func userConfigDir() (string, error) {
	// On macOS we prefer ~/.config (XDG-style) over ~/Library/Application Support
	// because every CLI tool we share with Linux developers uses XDG.
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".config"), nil
	}
	return os.UserConfigDir()
}
