//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"narthex/internal/account"
	"narthex/internal/auth"
	"narthex/internal/engine"
	"narthex/internal/store"
)

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func prepareServerConfig(t *testing.T, port int) string {
	t.Helper()
	path := filepath.Join(store.Dir(), store.ConfigFile)
	cfg := store.DefaultConfig()
	cfg.Hostname = "127.0.0.1"
	cfg.Port = port
	cfg.Language = "en"
	cfg.SessionSecret = store.RandomID(32)
	hash, err := auth.HashPassword("secret-123")
	if err != nil {
		t.Fatal(err)
	}
	cfg.PasswordHash = hash
	if err := account.EncryptUsername(cfg, store.DefaultUsername); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureDir(store.Dir()); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestEndToEndProxyLoginLaunch exercises the real server through the
// client's asset/proxy handler: login, card CRUD, start, and the one-time
// browser hand-off.
func TestEndToEndProxyLoginLaunch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	port := freeTCPPort(t)
	configPath := prepareServerConfig(t, port)
	e, err := engine.Start(engine.Options{ConfigPath: configPath})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Shutdown)
	go e.Serve()

	m := testManager(t)
	selectRemote(t, m, e.URL)

	do := func(method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rd)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, req)
		return rec
	}

	rec := do("POST", "/api/login", map[string]string{"username": "narthex", "password": "secret-123"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body.String())
	}
	rec = do("GET", "/api/session", nil, nil)
	if !strings.Contains(rec.Body.String(), `"authed":true`) {
		t.Fatalf("session = %s", rec.Body.String())
	}

	cardPort := freeTCPPort(t)
	create := map[string]any{
		"kind": "custom", "name": "e2e",
		"custom": map[string]any{
			"execMode": "shell", "exec": "/bin/sh", "command": "sleep 30",
			"portMode": "fixed", "port": cardPort, "proxyMode": "off",
		},
	}
	rec = do("POST", "/api/cards", create, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	var card map[string]any
	json.Unmarshal(rec.Body.Bytes(), &card)
	id, _ := card["id"].(string)
	if id == "" {
		t.Fatalf("card = %v", card)
	}
	t.Cleanup(func() {
		do("POST", "/api/cards/"+id+"/stop", nil, nil)
		do("DELETE", "/api/cards/"+id, nil, nil)
	})

	rec = do("POST", "/api/cards/"+id+"/start", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("start = %d %s", rec.Code, rec.Body.String())
	}
	time.Sleep(100 * time.Millisecond)

	rec = do("POST", "/api/launch", map[string]string{"cardId": id}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("launch = %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]string
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["url"] == "" {
		t.Fatalf("launch = %v", out)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(out["url"])
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("claim = %d", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, fmt.Sprintf(":%d/", cardPort)) {
		t.Fatalf("claim location = %q", loc)
	}
}
