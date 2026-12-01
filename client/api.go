package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type profileState struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Kind     string `json:"kind,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
	Active   bool   `json:"active"`
	Online   bool   `json:"online"`
}

type clientState struct {
	Lang     string            `json:"lang"`
	Strings  map[string]string `json:"strings"`
	Token    string            `json:"token"`
	Version  string            `json:"version"`
	Active   string            `json:"active"`
	Profiles []profileState    `json:"profiles"`
	Local    localInfo         `json:"local"`
}

func (m *Manager) state() clientState {
	m.mu.Lock()
	lang := normalizeLang(m.cfg.Language)
	active := m.cfg.Active
	profiles := append([]Profile(nil), m.cfg.Profiles...)
	local := m.localInfoLocked()
	m.localPassword = ""
	m.mu.Unlock()

	states := make([]profileState, 0, len(profiles))
	for _, p := range profiles {
		if p.Kind == "local" {
			// The local service has its own panel; it is not a remote login.
			continue
		}
		states = append(states, profileState{ID: p.ID, Name: p.Name, URL: p.URL, Kind: p.Kind, Insecure: p.Insecure, Active: p.ID == active})
	}
	var wg sync.WaitGroup
	for i := range states {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			states[i].Online = probeServer(states[i].URL, states[i].Insecure)
		}(i)
	}
	wg.Wait()

	return clientState{
		Lang:     lang,
		Strings:  clientStrings(lang),
		Token:    m.token,
		Version:  version,
		Active:   active,
		Profiles: states,
		Local:    local,
	}
}

func probeServer(raw string, insecure bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: insecure} // #nosec G402 -- user opt-in.
	client := &http.Client{Transport: tr, Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(strings.TrimRight(raw, "/") + "/api/session")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (m *Manager) serveClientAPI(w http.ResponseWriter, r *http.Request, path string) {
	switch path {
	case "/api/state":
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, m.state())
	case "/api/local/setup":
		m.postOnly(w, r, func(w http.ResponseWriter, req map[string]any) {
			port := intValue(req["port"])
			lan, _ := req["lan"].(bool)
			username, _ := req["username"].(string)
			password, _ := req["password"].(string)
			res, err := m.SetupLocal(LocalSetup{Port: port, LAN: lan, Username: username, Password: password})
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": m.errText(err)})
				return
			}
			writeJSON(w, http.StatusOK, res)
		})
	case "/api/local/restart":
		m.postOnly(w, r, func(w http.ResponseWriter, _ map[string]any) {
			if err := m.RestartLocal(); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": m.errText(err)})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "url": m.localURL})
		})
	case "/api/local/autostart":
		m.postOnly(w, r, func(w http.ResponseWriter, req map[string]any) {
			enabled, _ := req["enabled"].(bool)
			if err := m.SetLocalAutostart(enabled); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": m.errText(err)})
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		})
	case "/api/login":
		m.postOnly(w, r, m.handleLogin)
	case "/api/session":
		m.getOnly(w, r, m.handleSession)
	case "/api/select":
		m.postOnly(w, r, func(w http.ResponseWriter, req map[string]any) {
			id, _ := req["id"].(string)
			if err := m.Select(id); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": m.errText(err)})
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		})
	case "/api/profiles":
		m.postOnly(w, r, m.handleProfileSave)
	case "/api/profiles/delete":
		m.postOnly(w, r, m.handleProfileDelete)
	case "/api/local/start":
		m.postOnly(w, r, func(_ http.ResponseWriter, _ map[string]any) {
			if err := m.StartLocal(); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": m.errText(err)})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "url": m.localURL})
		})
	case "/api/local/stop":
		m.postOnly(w, r, func(_ http.ResponseWriter, _ map[string]any) {
			m.StopLocal()
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		})
	case "/api/forget":
		m.postOnly(w, r, func(w http.ResponseWriter, req map[string]any) {
			id, _ := req["id"].(string)
			m.Forget(id)
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		})
	case "/api/language":
		m.postOnly(w, r, func(w http.ResponseWriter, req map[string]any) {
			lang, _ := req["lang"].(string)
			if !knownLang(lang) {
				lang = langEN
			}
			m.mu.Lock()
			m.cfg.Language = lang
			_ = saveConfig(m.cfg)
			m.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "lang": lang, "strings": clientStrings(lang)})
		})
	case "/api/open":
		m.postOnly(w, r, m.handleOpen)
	default:
		http.NotFound(w, r)
	}
}

func (m *Manager) getOnly(w http.ResponseWriter, r *http.Request, fn func(http.ResponseWriter)) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	fn(w)
}

func (m *Manager) postOnly(w http.ResponseWriter, r *http.Request, fn func(http.ResponseWriter, map[string]any)) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !m.checkClientToken(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	var req map[string]any
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	fn(w, req)
}

func (m *Manager) handleProfileSave(w http.ResponseWriter, req map[string]any) {
	id, _ := req["id"].(string)
	name, _ := req["name"].(string)
	rawURL, _ := req["url"].(string)
	insecure, _ := req["insecure"].(bool)
	msg := clientStrings(m.lang())

	m.mu.Lock()
	defer m.mu.Unlock()
	if id != "" {
		p := m.cfg.find(id)
		if p == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": msg["error"]})
			return
		}
		if p.Kind != "local" {
			normalized, err := normalizeServerURL(rawURL)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg["invalidURL"]})
				return
			}
			p.URL = normalized
			p.Insecure = insecure
		}
		if strings.TrimSpace(name) != "" {
			p.Name = strings.TrimSpace(name)
		}
		_ = saveConfig(m.cfg)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": p.ID})
		return
	}
	p, err := m.cfg.addProfile(name, rawURL, insecure)
	if err != nil {
		text := msg["invalidURL"]
		if strings.Contains(err.Error(), "already") {
			text = msg["alreadyAdded"]
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": text})
		return
	}
	_ = saveConfig(m.cfg)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": p.ID})
}

func (m *Manager) handleProfileDelete(w http.ResponseWriter, req map[string]any) {
	id, _ := req["id"].(string)
	msg := clientStrings(m.lang())
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.cfg.find(id)
	if p == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": msg["error"]})
		return
	}
	if p.Kind == "local" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg["localUnsupported"]})
		return
	}
	m.cfg.removeProfile(id)
	if m.active != nil && m.active.profile.ID == id {
		m.active = nil
	}
	m.sessions.clear(id)
	_ = saveConfig(m.cfg)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleOpen asks the active server for a one-time launch URL and hands it
// to the system browser, where the claim endpoint installs a session cookie.
func (m *Manager) handleOpen(w http.ResponseWriter, req map[string]any) {
	msg := clientStrings(m.lang())
	r := m.activeRoute()
	if r == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": msg["noActive"]})
		return
	}
	cardID, _ := req["cardId"].(string)
	rawURL, _ := req["url"].(string)
	if cardID == "" {
		cardID = m.findCardByURL(r, rawURL)
	}
	if cardID == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": msg["openUnavailable"]})
		return
	}
	body, _ := json.Marshal(map[string]string{"cardId": cardID})
	var out struct {
		URL   string `json:"url"`
		Error string `json:"error"`
	}
	status, err := m.remoteDo(r, http.MethodPost, "/api/launch", bytes.NewReader(body), &out)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": msg["unreachable"]})
		return
	}
	if status != http.StatusOK || out.URL == "" {
		text := out.Error
		if text == "" {
			text = msg["openUnavailable"]
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": text})
		return
	}
	if err := m.nativeOpen(out.URL); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleLogin(w http.ResponseWriter, req map[string]any) {
	id, _ := req["id"].(string)
	username, _ := req["username"].(string)
	password, _ := req["password"].(string)
	msg := clientStrings(m.lang())
	if err := m.Select(id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": m.errText(err)})
		return
	}
	rte := m.activeRoute()
	if rte == nil || rte.profile.Kind == "local" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg["loginUnsupported"]})
		return
	}
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	var out struct {
		Error string `json:"error"`
	}
	status, err := m.remoteDo(rte, http.MethodPost, "/api/login", bytes.NewReader(body), &out)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": msg["unreachable"]})
		return
	}
	if status != http.StatusOK {
		text := out.Error
		if text == "" {
			text = msg["loginFailed"]
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": text})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) handleSession(w http.ResponseWriter) {
	rte := m.activeRoute()
	if rte == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"authed": false})
		return
	}
	var out struct {
		Authed bool `json:"authed"`
	}
	status, err := m.remoteDo(rte, http.MethodGet, "/api/session", nil, &out)
	if err != nil || status != http.StatusOK {
		writeJSON(w, http.StatusOK, map[string]bool{"authed": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"authed": out.Authed})
}

func intValue(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}

func (m *Manager) findCardByURL(r *route, raw string) string {
	var list struct {
		Cards []struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		} `json:"cards"`
	}
	if _, err := m.remoteDo(r, http.MethodGet, "/api/cards", nil, &list); err != nil {
		return ""
	}
	want := resolveAgainst(r.target, raw)
	for _, c := range list.Cards {
		if c.ID == "" || c.URL == "" {
			continue
		}
		if resolveAgainst(r.target, c.URL) == want {
			return c.ID
		}
	}
	return ""
}

func resolveAgainst(base *url.URL, raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return base.ResolveReference(u).String()
}

func (m *Manager) errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
