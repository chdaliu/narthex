package main

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"narthex/internal/auth"
	"narthex/internal/store"
	"narthex/web"
)

// route is the active server plus its cookie jar and proxy.
type route struct {
	profile  Profile
	target   *url.URL
	jar      http.CookieJar
	insecure bool
	proxy    *httputil.ReverseProxy
}

// Manager is the Wails asset handler: it serves the dashboard and proxies
// its API to the selected server, or serves the connection manager.
type Manager struct {
	mu       sync.Mutex
	cfg      *Config
	sessions *sessionStore
	app      *application.App
	token    string
	active   *route

	localStop     func()
	localURL      string
	localErr      string
	localPassword string
	localExternal bool

	openURL func(string) error

	indexHTML   []byte
	managerHTML []byte
}

// NewManager loads the client config and prepares the injected dashboard
// page.
func NewManager() (*Manager, error) {
	local := localSupported()
	cfg, err := loadConfig(local)
	if err != nil {
		return nil, err
	}
	sessions, err := loadSessionStore()
	if err != nil {
		return nil, err
	}
	index, err := web.Files.ReadFile("index.html")
	if err != nil {
		return nil, err
	}
	managerHTML, err := managerAssets.ReadFile("frontend/dist/manager.html")
	if err != nil {
		return nil, err
	}
	m := &Manager{
		cfg:      cfg,
		sessions: sessions,
		token:    store.RandomID(16),
	}
	m.indexHTML = []byte(strings.ReplaceAll(injectClientScripts(string(index), "{{TOKEN}}"), "{{TOKEN}}", m.token))
	m.managerHTML = []byte(strings.ReplaceAll(string(managerHTML), "{{TOKEN}}", m.token))
	if local {
		p := cfg.ensureLocalProfile()
		port := 9090
		if sc, err := store.LoadConfig(filepath.Join(store.Dir(), store.ConfigFile)); err == nil && sc.Port > 0 {
			port = sc.Port
		}
		p.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
		if err := saveConfig(cfg); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// SetApp supplies the Wails app used for native browser opens.
func (m *Manager) SetApp(app *application.App) { m.app = app }

// Bootstrap selects the remembered server, starting the embedded service
// on desktop on first launch.
func (m *Manager) Bootstrap() {
	m.mu.Lock()
	activeID := m.cfg.Active
	known := m.cfg.find(activeID) != nil
	canHost := localSupported()
	localConfigured := canHost && m.localConfiguredLocked()
	if (!canHost && activeID == "local") || (activeID == "local" && !localConfigured) {
		// First run on desktop, or a stale local profile on mobile: show
		// the connection manager instead of creating a random service.
		m.cfg.Active = ""
		activeID = ""
		_ = saveConfig(m.cfg)
	}
	m.mu.Unlock()

	if activeID == "local" && localConfigured {
		if err := m.StartLocal(); err == nil {
			_ = m.Select("local")
		}
		return
	}
	if activeID != "" && activeID != "local" && known {
		_ = m.Select(activeID)
	}
}

// Select switches the active server profile and rebuilds its proxy.
func (m *Manager) Select(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.selectLocked(id)
}

func (m *Manager) selectLocked(id string) error {
	p := m.cfg.find(id)
	if p == nil {
		return fmt.Errorf("unknown server %q", id)
	}
	if p.Kind == "local" {
		if !m.localConfiguredLocked() {
			return errors.New(clientStrings(m.cfg.Language)["setupFirst"])
		}
		if m.localURL == "" {
			if err := m.startLocalEngineLocked(); err != nil && m.localURL == "" {
				return err
			}
		}
		p.URL = m.localURL
	} else if !probeServer(p.URL, p.Insecure) {
		return errors.New(clientStrings(m.cfg.Language)["unreachable"])
	}
	target, err := url.Parse(p.URL)
	if err != nil || target.Host == "" {
		return fmt.Errorf("invalid server URL %q", p.URL)
	}
	r := &route{profile: *p, target: target, jar: m.sessions.jar(p.ID), insecure: p.Insecure}
	r.proxy = m.newProxy(r)
	m.active = r
	m.cfg.Active = id
	return saveConfig(m.cfg)
}

// StartLocal starts the embedded server on desktop.
func (m *Manager) StartLocal() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !localSupported() {
		return errors.New(clientStrings(m.cfg.Language)["localUnsupported"])
	}
	if !m.localConfiguredLocked() {
		return errors.New(clientStrings(m.cfg.Language)["setupFirst"])
	}
	if m.localURL != "" && m.localStop != nil {
		return nil
	}
	m.localErr = ""
	return m.startLocalEngineLocked()
}

// StopLocal stops the embedded server and clears the local session. It is
// the explicit "Stop" action, so the next launch shows the manager rather
// than starting the service again.
func (m *Manager) StopLocal() {
	m.stopLocal(true)
}

func (m *Manager) stopLocal(clearActive bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.localExternal {
		// The service was started outside this client (launchd or a CLI
		// server); only its own manager may stop it.
		return
	}
	if m.localStop != nil {
		m.localStop()
		m.localStop = nil
	}
	m.localURL = ""
	m.localErr = ""
	m.localExternal = false
	if clearActive && m.active != nil && m.active.profile.Kind == "local" {
		m.active = nil
		m.cfg.Active = ""
		_ = saveConfig(m.cfg)
	}
}

// Close releases the embedded server on application shutdown but keeps the
// active local profile, so the next launch starts it again.
func (m *Manager) Close() {
	m.stopLocal(false)
}

// Forget clears the saved session of a profile.
func (m *Manager) Forget(id string) {
	m.sessions.clear(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != nil && m.active.profile.ID == id {
		m.active.jar = m.sessions.jar(id)
		m.active.proxy = m.newProxy(m.active)
	}
}

func (m *Manager) activeRoute() *route {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

func (m *Manager) baseTransport(insecure bool) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ForceAttemptHTTP2 = true
	tr.ResponseHeaderTimeout = 60 * time.Second
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: insecure} // #nosec G402 -- opt-in for self-signed LAN servers.
	return tr
}

func (m *Manager) proxyTransport(r *route) *proxyTransport {
	return &proxyTransport{
		base: m.baseTransport(r.insecure),
		jar:  r.jar,
		onCookies: func(u *url.URL, cookies []*http.Cookie) {
			m.sessions.record(r.profile.ID, u.String(), cookies)
		},
	}
}

// remoteDo performs an authenticated JSON request against the active
// server without going through the webview.
func (m *Manager) remoteDo(r *route, method, path string, body io.Reader, out any) (int, error) {
	u := *r.target
	u.Path = strings.TrimRight(u.Path, "/") + path
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: m.proxyTransport(r), Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode, nil
}

// nativeOpen hands a URL to the system browser (or the platform browser on
// mobile).
func (m *Manager) nativeOpen(u string) error {
	if m.openURL != nil {
		return m.openURL(u)
	}
	if application.System.IsMobile() {
		application.Mobile.OpenURL(u)
		return nil
	}
	if m.app == nil {
		return errors.New("browser is not available")
	}
	return m.app.Browser.OpenURL(u)
}

// localCookie installs the embedded engine's session so the dashboard skips
// the login page on desktop.
func (m *Manager) localCookie(base, token string) {
	m.sessions.setCookie("local", base, auth.SessionCookieName, token, time.Now().Add(30*24*time.Hour))
}
