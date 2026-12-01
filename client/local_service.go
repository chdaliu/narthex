package main

import (
	"fmt"
	"net"
	"path/filepath"
	"strconv"

	"narthex/internal/account"
	"narthex/internal/netutil"
	"narthex/internal/store"
)

// LocalSetup is the first-run/reconfigure form for the desktop service.
type LocalSetup struct {
	Port     int    `json:"port"`
	LAN      bool   `json:"lan"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// LocalSetupResult is returned after the local service was configured and
// started. Password is set only when one was generated.
type LocalSetupResult struct {
	URL      string   `json:"url"`
	Password string   `json:"password,omitempty"`
	Username string   `json:"username"`
	LANURLs  []string `json:"lanUrls,omitempty"`
}

// localInfo is the local-service half of the client state.
type localInfo struct {
	Supported          bool     `json:"supported"`
	Configured         bool     `json:"configured"`
	Running            bool     `json:"running"`
	External           bool     `json:"external"`
	URL                string   `json:"url,omitempty"`
	Port               int      `json:"port"`
	LAN                bool     `json:"lan"`
	Username           string   `json:"username,omitempty"`
	Error              string   `json:"error,omitempty"`
	Password           string   `json:"password,omitempty"`
	AutostartSupported bool     `json:"autostartSupported"`
	AutostartInstalled bool     `json:"autostartInstalled"`
	AutostartLoaded    bool     `json:"autostartLoaded"`
	AutostartLabel     string   `json:"autostartLabel,omitempty"`
	BrewManaged        bool     `json:"brewManaged,omitempty"`
	LANURLs            []string `json:"lanUrls,omitempty"`
}

func serverConfigPath() string {
	return filepath.Join(store.Dir(), store.ConfigFile)
}

// SetupLocal configures and starts the embedded service. It is desktop-only.
func (m *Manager) SetupLocal(req LocalSetup) (LocalSetupResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setupLocalLocked(req)
}

// RestartLocal restarts the local service (embedded or launchd-managed).
func (m *Manager) RestartLocal() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.restartLocalLocked()
}

// SetLocalAutostart installs or removes the login-time service job.
func (m *Manager) SetLocalAutostart(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.setLocalAutostartLocked(enabled)
}

func (m *Manager) localInfo() localInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.localInfoLocked()
}

// localConfiguredLocked reports whether the server config file exists and
// parses. Caller holds m.mu.
func (m *Manager) localConfiguredLocked() bool {
	_, err := store.LoadConfig(serverConfigPath())
	return err == nil
}

// localInfoLocked assembles the current local-service status. Caller holds
// m.mu.
func (m *Manager) localInfoLocked() localInfo {
	info := localInfo{
		Supported: localSupported(),
		Running:   m.localStop != nil || m.localExternal,
		External:  m.localExternal,
		URL:       m.localURL,
		Password:  m.localPassword,
		Error:     m.localErr,
	}
	if !localSupported() {
		return info
	}
	cfg, err := store.LoadConfig(serverConfigPath())
	if err == nil {
		info.Configured = true
		info.Port = cfg.Port
		info.LAN = isWildcardHost(cfg.Hostname)
		if name, err := account.ResolveUsername(cfg); err == nil {
			info.Username = name
		}
		if info.URL == "" {
			info.URL = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
		}
		if info.LAN {
			info.LANURLs = lanURLs(cfg.Port)
		}
		if !info.Running && !m.localExternal && probeServer(info.URL, false) {
			info.Running = true
			info.External = true
			m.localExternal = true
			m.localURL = info.URL
			m.localErr = ""
		}
	}
	if supported, installed, loaded, label := m.localAutostartStatusLocked(); supported {
		info.AutostartSupported = true
		info.AutostartInstalled = installed
		info.AutostartLoaded = loaded
		info.AutostartLabel = label
		info.BrewManaged = m.localBrewManagedLocked()
	}
	return info
}

func isWildcardHost(host string) bool {
	return host == "" || host == "0.0.0.0" || host == "::"
}

func lanURLs(port int) []string {
	var out []string
	for _, ip := range netutil.LANIPv4s() {
		out = append(out, "http://"+net.JoinHostPort(ip, strconv.Itoa(port)))
	}
	return out
}

// checkLocalPort fails early when the requested port cannot be bound, so a
// setup attempt does not leave a config pointing at an unusable port.
func checkLocalPort(host string, port int) error {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return ln.Close()
}
