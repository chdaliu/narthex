//go:build darwin || linux

package main

import (
	"errors"
	"path/filepath"
	"time"

	"narthex/internal/engine"
	"narthex/internal/store"
)

// localSupported reports whether this build can host the embedded Narthex
// service. Mobile builds connect to a remote server instead.
func localSupported() bool { return true }

// startLocalEngineLocked starts the in-process service. Caller holds m.mu.
func (m *Manager) startLocalEngineLocked() error {
	configPath := filepath.Join(store.Dir(), store.ConfigFile)
	e, err := engine.Start(engine.Options{
		ConfigPath:       configPath,
		BindHostname:     "127.0.0.1",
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
			m.localErr = err.Error()
			m.mu.Unlock()
		}
	}()
	return nil
}
