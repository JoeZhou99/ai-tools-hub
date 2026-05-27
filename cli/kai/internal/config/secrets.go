package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

const secretsFileName = "secrets.json"

// Secrets stores named secrets in a separate file from the main config to
// avoid accidentally leaking tokens when sharing configuration.
type Secrets struct {
	Entries map[string]string `json:"entries"`
}

// LoadSecrets reads the secrets file. Missing file => empty Secrets.
func LoadSecrets() (*Secrets, error) {
	path, err := secretsPath()
	if err != nil {
		return nil, err
	}
	b, readErr := os.ReadFile(path)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			return &Secrets{Entries: make(map[string]string)}, nil
		}
		return nil, readErr
	}
	var s Secrets
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if s.Entries == nil {
		s.Entries = make(map[string]string)
	}
	return &s, nil
}

// Save persists the secrets atomically with restricted permissions.
func (s *Secrets) Save() error {
	path, err := secretsPath()
	if err != nil {
		return err
	}
	if mkErr := os.MkdirAll(filepath.Dir(path), 0o700); mkErr != nil {
		return mkErr
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if wErr := os.WriteFile(tmp, b, 0o600); wErr != nil {
		return wErr
	}
	return os.Rename(tmp, path)
}

// Set adds or overwrites a named secret.
func (s *Secrets) Set(name, value string) { s.Entries[name] = value }

// Get retrieves a named secret.
func (s *Secrets) Get(name string) (string, bool) {
	v, ok := s.Entries[name]
	return v, ok
}

// Delete removes a named secret and reports whether it existed.
func (s *Secrets) Delete(name string) bool {
	_, ok := s.Entries[name]
	if ok {
		delete(s.Entries, name)
	}
	return ok
}

// List returns all secret names sorted alphabetically.
func (s *Secrets) List() []string {
	names := make([]string, 0, len(s.Entries))
	for k := range s.Entries {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func secretsPath() (string, error) {
	dir, err := userConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, dirName, secretsFileName), nil
}
