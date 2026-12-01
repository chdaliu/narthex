package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err := os.MkdirAll(filepath.Join(home, ".config", "narthex"), 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	return m
}

func selectRemote(t *testing.T, m *Manager, raw string) {
	t.Helper()
	m.mu.Lock()
	p, err := m.cfg.addProfile("Test", raw, false)
	if err != nil {
		m.mu.Unlock()
		t.Fatal(err)
	}
	m.mu.Unlock()
	if err := m.Select(p.ID); err != nil {
		t.Fatal(err)
	}
}

func TestProxyLoginAndSession(t *testing.T) {
	var sawSession bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/session":
			c, err := r.Cookie("narthex_session")
			json.NewEncoder(w).Encode(map[string]any{"authed": err == nil && c.Value == "good"})
		case "/api/login":
			http.SetCookie(w, &http.Cookie{Name: "narthex_session", Value: "good", Path: "/", HttpOnly: true})
			io.WriteString(w, `{"ok":true}`)
		case "/api/cards":
			c, err := r.Cookie("narthex_session")
			sawSession = err == nil && c.Value == "good"
			if !sawSession {
				w.WriteHeader(http.StatusUnauthorized)
				io.WriteString(w, `{"error":"unauthorized"}`)
				return
			}
			io.WriteString(w, `{"cards":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	m := testManager(t)
	selectRemote(t, m, upstream.URL)

	// The dashboard index is served locally with the client badge.
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/__client/badge.js") {
		t.Fatalf("index = %d %q", rec.Code, rec.Body.String()[:min(120, rec.Body.Len())])
	}

	// Login goes through the proxy; its Set-Cookie must be swallowed into
	// the Go jar, not exposed to the webview.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"n","password":"p"}`))
	req.Header.Set("Origin", "http://wails.localhost")
	m.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("login leaked cookies: %v", rec.Result().Cookies())
	}

	// The next request carries the jar cookie and the proxy rewrites the
	// cross-origin headers.
	rec = httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/api/cards", nil))
	if rec.Code != http.StatusOK || !sawSession {
		t.Fatalf("cards = %d, sawSession=%v body=%s", rec.Code, sawSession, rec.Body.String())
	}
}

func TestNoServerRedirectsToManager(t *testing.T) {
	m := testManager(t)
	m.mu.Lock()
	m.cfg.Active = ""
	m.active = nil
	m.mu.Unlock()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Accept", "text/html")
	m.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "__client/manager.js") {
		t.Fatalf("no server index = %d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/api/session", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no server API = %d", rec.Code)
	}
}

func TestManagerStateAndOpen(t *testing.T) {
	var launched string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/session":
			io.WriteString(w, `{"authed":true}`)
		case r.URL.Path == "/api/cards":
			io.WriteString(w, `{"cards":[{"id":"c1","url":"http://example.test:8000/"}]}`)
		case r.URL.Path == "/api/launch" && r.Method == "POST":
			io.WriteString(w, `{"url":"http://example.test:9090/api/launch/claim?ticket=t"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	m := testManager(t)
	selectRemote(t, m, upstream.URL)
	m.openURL = func(u string) error { launched = u; return nil }

	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/__client/api/state", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("state = %d", rec.Code)
	}
	var st clientState
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Profiles) == 0 || st.Token == "" || st.Strings["servers"] == "" {
		t.Fatalf("state = %+v", st)
	}

	// The manager page carries the CSRF token.
	rec = httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/__client/", nil))
	if !strings.Contains(rec.Body.String(), st.Token) {
		t.Fatal("manager page missing token")
	}

	body := strings.NewReader(`{"cardId":"c1"}`)
	req := httptest.NewRequest("POST", "/__client/api/open", body)
	req.Header.Set("X-Narthex-Client", st.Token)
	rec = httptest.NewRecorder()
	m.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("open = %d %s", rec.Code, rec.Body.String())
	}
	if launched != "http://example.test:9090/api/launch/claim?ticket=t" {
		t.Fatalf("launched = %q", launched)
	}

	// Mutating client endpoints reject requests without the token.
	req = httptest.NewRequest("POST", "/__client/api/open", strings.NewReader(`{"cardId":"c1"}`))
	rec = httptest.NewRecorder()
	m.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("tokenless open = %d", rec.Code)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
