//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"narthex/internal/account"
	"narthex/internal/auth"
	"narthex/internal/autostart"
	"narthex/internal/engine"
	"narthex/internal/store"
)

// localSupported reports whether this build can host the embedded Narthex
// service. Mobile builds connect to a remote server instead.
func localSupported() bool { return true }

func autostartSpec() autostart.Spec {
	return autostart.Spec{Kind: autostart.KindServe, ConfigPath: serverConfigPath()}
}

// startLocalEngineLocked starts the in-process service. Caller holds m.mu.
func (m *Manager) startLocalEngineLocked() error {
	msg := clientStrings(m.cfg.Language)
	if !m.localConfiguredLocked() {
		return errors.New(msg["setupFirst"])
	}
	if supported, installed, _, _ := m.localAutostartStatusLocked(); supported && installed && !m.localExternal {
		// A launchd job owns the service. Wait for it instead of binding the
		// same port in-process (KeepAlive would otherwise fight us).
		cfg, err := store.LoadConfig(serverConfigPath())
		if err != nil {
			return err
		}
		url := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
		if waitForHTTP(url + "/api/session") {
			m.localURL = url
			m.localExternal = true
			m.localErr = ""
			return nil
		}
		return errors.New(msg["serviceStartFailed"])
	}
	e, err := engine.Start(engine.Options{
		ConfigPath:       serverConfigPath(),
		Lang:             m.cfg.Language,
		DisableAutostart: true,
	})
	if err != nil {
		var running *engine.AlreadyRunningError
		if errors.As(err, &running) {
			// A manually started (or launchd) server owns the configured
			// port and its own credentials: point the local profile at it
			// and let the dashboard's normal login page handle access.
			m.localURL = running.URL
			m.localExternal = true
			m.localErr = ""
			p := m.cfg.ensureLocalProfile()
			p.URL = running.URL
			_ = saveConfig(m.cfg)
			return nil
		}
		m.localErr = err.Error()
		return err
	}
	m.localStop = e.Shutdown
	m.localURL = e.URL
	m.localExternal = false
	m.localErr = ""
	m.localPassword = e.Info.GeneratedPassword
	p := m.cfg.ensureLocalProfile()
	p.URL = e.URL
	m.localCookie(e.URL, e.SessionToken(30*24*time.Hour))
	_ = saveConfig(m.cfg)
	go func() {
		if err := e.Serve(); err != nil {
			m.mu.Lock()
			m.localStop = nil
			m.localErr = err.Error()
			m.mu.Unlock()
		}
	}()
	return nil
}

// setupLocalLocked creates or updates the server config and starts the
// embedded service. Caller holds m.mu.
func (m *Manager) setupLocalLocked(req LocalSetup) (LocalSetupResult, error) {
	msg := clientStrings(m.cfg.Language)
	if !localSupported() {
		return LocalSetupResult{}, errors.New(msg["localUnsupported"])
	}
	if m.localExternal {
		return LocalSetupResult{}, errors.New(msg["stopServiceFirst"])
	}

	cfg, err := store.LoadConfig(serverConfigPath())
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return LocalSetupResult{}, err
	}
	if !exists {
		cfg = store.DefaultConfig()
	}
	oldUsername := ""
	if exists {
		if name, err := account.ResolveUsername(cfg); err == nil {
			oldUsername = name
		}
	}

	if req.Port == 0 {
		if exists {
			req.Port = cfg.Port
		} else {
			req.Port = 9090
		}
	}
	if req.Port < 1 || req.Port > 65535 {
		return LocalSetupResult{}, errors.New(msg["invalidPort"])
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		if oldUsername != "" {
			username = oldUsername
		} else {
			username = store.DefaultUsername
		}
	}
	if username == "" || len(username) > 32 {
		return LocalSetupResult{}, errors.New(msg["invalidUsername"])
	}

	generated := ""
	passwordChanged := false
	if req.Password != "" {
		if len(req.Password) < 6 {
			return LocalSetupResult{}, errors.New(msg["passwordTooShort"])
		}
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			return LocalSetupResult{}, err
		}
		cfg.PasswordHash = hash
		passwordChanged = true
	} else if cfg.PasswordHash == "" {
		generated = auth.GeneratePassword(16)
		hash, err := auth.HashPassword(generated)
		if err != nil {
			return LocalSetupResult{}, err
		}
		cfg.PasswordHash = hash
		passwordChanged = true
	}

	if m.localStop != nil {
		m.localStop()
		m.localStop = nil
		m.localURL = ""
		m.localExternal = false
	}
	host := "127.0.0.1"
	if req.LAN {
		host = "0.0.0.0"
	}
	if err := checkLocalPort(host, req.Port); err != nil {
		// Put the previously-running embedded service back when the new
		// port cannot be bound.
		_ = m.startLocalEngineLocked()
		return LocalSetupResult{}, errors.New(msg["portBusy"])
	}

	cfg.Port = req.Port
	cfg.Hostname = host
	if m.cfg.Language != "" {
		cfg.Language = m.cfg.Language
	}
	if cfg.SessionSecret == "" || passwordChanged {
		cfg.SessionSecret = store.RandomID(32)
	}
	if cfg.UsernameEnc == "" || passwordChanged || username != oldUsername {
		if err := account.EncryptUsername(cfg, username); err != nil {
			return LocalSetupResult{}, err
		}
	}
	if err := store.EnsureDir(filepath.Dir(serverConfigPath())); err != nil {
		return LocalSetupResult{}, err
	}
	if err := store.SaveConfig(serverConfigPath(), cfg); err != nil {
		return LocalSetupResult{}, err
	}
	if err := m.startLocalEngineLocked(); err != nil {
		return LocalSetupResult{}, err
	}
	if err := m.selectLocked("local"); err != nil {
		return LocalSetupResult{}, err
	}
	m.localPassword = generated
	res := LocalSetupResult{URL: m.localURL, Password: generated, Username: username}
	if req.LAN {
		res.LANURLs = lanURLs(req.Port)
	}
	return res, nil
}

// restartLocalLocked restarts the local service. Caller holds m.mu.
func (m *Manager) restartLocalLocked() error {
	msg := clientStrings(m.cfg.Language)
	if !m.localConfiguredLocked() {
		return errors.New(msg["setupFirst"])
	}
	wasActive := m.cfg.Active == "local"
	if m.localExternal {
		supported, installed, _, _ := m.localAutostartStatusLocked()
		if !supported || !installed {
			return errors.New(msg["externalService"])
		}
		if err := autostart.Restart(autostartSpec()); err != nil {
			return err
		}
		cfg, _ := store.LoadConfig(serverConfigPath())
		url := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
		if !waitForHTTP(url + "/api/session") {
			return errors.New(msg["serviceStartFailed"])
		}
		m.localURL = url
		m.localExternal = true
		m.localErr = ""
		if wasActive {
			return m.selectLocked("local")
		}
		return nil
	}
	if supported, installed, _, _ := m.localAutostartStatusLocked(); supported && installed {
		// The job exists but is not loaded (e.g. it was booted out). Reload
		// it instead of starting a second embedded server on the same port.
		if m.localStop != nil {
			m.localStop()
			m.localStop = nil
			m.localURL = ""
		}
		if _, err := autostart.Install(autostartSpec()); err != nil {
			return err
		}
		cfg, _ := store.LoadConfig(serverConfigPath())
		url := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
		if !waitForHTTP(url + "/api/session") {
			return errors.New(msg["serviceStartFailed"])
		}
		m.localURL = url
		m.localExternal = true
		m.localErr = ""
		if wasActive {
			return m.selectLocked("local")
		}
		return nil
	}
	if m.localStop != nil {
		m.localStop()
		m.localStop = nil
		m.localURL = ""
	}
	if err := m.startLocalEngineLocked(); err != nil {
		return err
	}
	if wasActive {
		return m.selectLocked("local")
	}
	return nil
}

func (m *Manager) localBrewManagedLocked() bool {
	return autostart.BrewManaged()
}

func (m *Manager) localAutostartStatusLocked() (supported, installed, loaded bool, label string) {
	spec := autostartSpec()
	st, err := autostart.Status(spec)
	if errors.Is(err, autostart.ErrUnsupportedOS) {
		return false, false, false, autostart.Label(spec)
	}
	if err != nil {
		return true, false, false, autostart.Label(spec)
	}
	return true, st.Installed, st.Loaded, st.Label
}

// setLocalAutostartLocked hands the local service to launchd (macOS) or
// removes that job. Caller holds m.mu.
func (m *Manager) setLocalAutostartLocked(enabled bool) error {
	msg := clientStrings(m.cfg.Language)
	supported, installed, _, _ := m.localAutostartStatusLocked()
	if !supported {
		return errors.New(msg["autostartUnsupported"])
	}
	spec := autostartSpec()
	if !enabled {
		if !installed {
			return nil
		}
		if _, err := autostart.Uninstall(spec); err != nil {
			return err
		}
		m.localExternal = false
		m.localURL = ""
		if m.cfg.Active == "local" {
			m.active = nil
			m.cfg.Active = ""
			_ = saveConfig(m.cfg)
		}
		return nil
	}
	if !m.localConfiguredLocked() {
		return errors.New(msg["setupFirst"])
	}
	if m.localExternal {
		if installed {
			return nil
		}
		return errors.New(msg["stopServiceFirst"])
	}
	if autostart.BrewManaged() {
		return errors.New(msg["autostartBrewManaged"])
	}

	cfg, err := store.LoadConfig(serverConfigPath())
	if err != nil {
		return err
	}
	if m.localStop != nil {
		m.localStop()
		m.localStop = nil
		m.localURL = ""
	}
	if _, err := autostart.Install(spec); err != nil {
		_ = m.startLocalEngineLocked()
		return err
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
	m.localURL = url
	m.localExternal = true
	m.localErr = ""
	if !waitForHTTP(url + "/api/session") {
		return errors.New(msg["serviceStartFailed"])
	}
	if m.active == nil || m.cfg.Active == "local" {
		_ = m.selectLocked("local")
	}
	return nil
}

// waitForHTTP polls the local service until it answers or times out.
func waitForHTTP(url string) bool {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if probeServer(url, false) {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}
