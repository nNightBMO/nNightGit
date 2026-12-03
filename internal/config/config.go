// Package config stores nNightGit application state as JSON.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Defaults holds the repository-creation defaults.
type Defaults struct {
	Visibility        string `json:"visibility,omitempty"` // "" | "private" | "public" | "internal"
	Description       string `json:"description,omitempty"`
	License           string `json:"license,omitempty"`           // SPDX key, e.g. "MIT"
	Gitignore         string `json:"gitignore,omitempty"`         // template, e.g. "Go"
	AddReadme         *bool  `json:"add_readme,omitempty"`        // default true
	PushAfterCreate   *bool  `json:"push_after_create,omitempty"` // default true
	CommitMessageFile string `json:"commit_message_file,omitempty"`
}

// IsPrivate reports whether the default visibility is private.
func (d Defaults) IsPrivate() bool { return d.Visibility != "public" && d.Visibility != "internal" }

// ReadmeOn reports whether README should be created by default.
func (d Defaults) ReadmeOn() bool { return d.AddReadme == nil || *d.AddReadme }

// PushOn reports whether repositories should be pushed after creation.
func (d Defaults) PushOn() bool { return d.PushAfterCreate == nil || *d.PushAfterCreate }

// Config is the on-disk application state.
type Config struct {
	Recent          []string `json:"recent"` // recently opened repository directories
	LastRepo        string   `json:"last_repo,omitempty"`
	LastAccountRepo string   `json:"last_account_repo,omitempty"`
	Defaults        Defaults `json:"defaults"`
}

// Path returns the configuration file location (~/.config/ngit/config.json).
func Path() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ngit", "config.json"), nil
}

// Load reads the configuration, returning defaults when missing.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return &Config{}, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{}, nil
		}
		return &Config{}, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return &Config{}, fmt.Errorf("invalid config %s: %w", p, err)
	}
	return &c, nil
}

// Save writes the configuration atomically.
func (c *Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// TouchRecent moves dir to the front of the recent list (max 12 entries).
func (c *Config) TouchRecent(dir string) {
	out := make([]string, 0, len(c.Recent)+1)
	out = append(out, dir)
	for _, d := range c.Recent {
		if d != dir && len(out) <= 12 {
			out = append(out, d)
		}
	}
	c.Recent = out
	c.LastRepo = dir
}
