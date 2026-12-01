package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"narthex/internal/store"
)

// Profile is one managed Narthex server. Client.json only stores the
// address and label; credentials live in the encrypted session file.
type Profile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	// Kind is "local" for the embedded desktop service; empty for a
	// remote server.
	Kind string `json:"kind,omitempty"`
	// Insecure skips TLS verification for a self-signed HTTPS server.
	Insecure bool `json:"insecure,omitempty"`
}

// Config is the persisted client state.
type Config struct {
	Profiles []Profile `json:"profiles"`
	Active   string    `json:"active,omitempty"`
	Language string    `json:"language,omitempty"`
}

func clientConfigPath() string {
	return filepath.Join(clientDir(), "client.json")
}

func defaultConfig(local bool) *Config {
	c := &Config{}
	if local {
		c.Profiles = []Profile{{ID: "local", Name: "This device", URL: "http://127.0.0.1:9090", Kind: "local"}}
		c.Active = "local"
	}
	return c
}

func loadConfig(local bool) (*Config, error) {
	b, err := os.ReadFile(clientConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			c := defaultConfig(local)
			if err := saveConfig(c); err != nil {
				return nil, err
			}
			return c, nil
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse client config: %w", err)
	}
	if c.Language != "" && !knownLang(c.Language) {
		c.Language = ""
	}
	return &c, nil
}

func saveConfig(c *Config) error {
	if err := store.EnsureDir(clientDir()); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	path := clientConfigPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (c *Config) find(id string) *Profile {
	for i := range c.Profiles {
		if c.Profiles[i].ID == id {
			return &c.Profiles[i]
		}
	}
	return nil
}

// normalizeServerURL accepts a bare host (http:// is assumed) and returns a
// canonical root URL. Narthex does not support mounting under a path.
func normalizeServerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty URL")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	if u.User != nil {
		return "", fmt.Errorf("credentials in the URL are not allowed")
	}
	if u.Host == "" {
		return "", fmt.Errorf("missing host")
	}
	if p := strings.Trim(u.Path, "/"); p != "" {
		return "", fmt.Errorf("server URL must not contain a path")
	}
	return u.Scheme + "://" + u.Host, nil
}

func (c *Config) addProfile(name, rawURL string, insecure bool) (Profile, error) {
	normalized, err := normalizeServerURL(rawURL)
	if err != nil {
		return Profile{}, err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = normalized
	}
	if len(name) > 64 {
		name = name[:64]
	}
	for _, p := range c.Profiles {
		if p.URL == normalized && p.Kind != "local" {
			return Profile{}, fmt.Errorf("server already added")
		}
	}
	p := Profile{ID: store.RandomID(6), Name: name, URL: normalized, Insecure: insecure}
	c.Profiles = append(c.Profiles, p)
	return p, nil
}

func (c *Config) removeProfile(id string) {
	for i := range c.Profiles {
		if c.Profiles[i].ID == id {
			c.Profiles = append(c.Profiles[:i], c.Profiles[i+1:]...)
			break
		}
	}
	if c.Active == id {
		c.Active = ""
	}
}

func (c *Config) ensureLocalProfile() *Profile {
	if p := c.find("local"); p != nil {
		if p.Kind == "" {
			p.Kind = "local"
		}
		return p
	}
	c.Profiles = append(c.Profiles, Profile{ID: "local", Name: "This device", URL: "http://127.0.0.1:9090", Kind: "local"})
	return &c.Profiles[len(c.Profiles)-1]
}
