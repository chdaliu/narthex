package engine_test

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"narthex/internal/account"
	"narthex/internal/auth"
	"narthex/internal/engine"
	"narthex/internal/store"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func writeConfig(t *testing.T, path string, port int) {
	t.Helper()
	cfg := store.DefaultConfig()
	cfg.Hostname = "127.0.0.1"
	cfg.Port = port
	cfg.SessionSecret = store.RandomID(32)
	hash, err := auth.HashPassword("secret-123")
	if err != nil {
		t.Fatal(err)
	}
	cfg.PasswordHash = hash
	if err := account.EncryptUsername(cfg, store.DefaultUsername); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureDir(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
}

func TestStartServesAndDetectsExisting(t *testing.T) {
	port := freePort(t)
	configPath := filepath.Join(t.TempDir(), store.ConfigFile)
	writeConfig(t, configPath, port)

	e, err := engine.Start(engine.Options{ConfigPath: configPath})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Shutdown()
	if e.URL != "http://127.0.0.1:"+strconv.Itoa(port) {
		t.Fatalf("URL = %q", e.URL)
	}
	go e.Serve()

	resp, err := http.Get(e.URL + "/api/session")
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || body["authed"] != false {
		t.Fatalf("session = %d %v", resp.StatusCode, body)
	}

	req, _ := http.NewRequest("GET", e.URL+"/api/session", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: e.SessionToken(24 * time.Hour)})
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if body["authed"] != true {
		t.Fatalf("embedded session not accepted: %v", body)
	}

	if _, err := engine.Start(engine.Options{ConfigPath: configPath}); !errors.Is(err, engine.ErrAlreadyRunning) {
		t.Fatalf("second start = %v, want ErrAlreadyRunning", err)
	}
}

func TestServeReturnsNilOnShutdown(t *testing.T) {
	port := freePort(t)
	configPath := filepath.Join(t.TempDir(), store.ConfigFile)
	writeConfig(t, configPath, port)
	e, err := engine.Start(engine.Options{ConfigPath: configPath})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- e.Serve() }()
	deadline := time.Now().Add(2 * time.Second)
	for !probeOK(e.URL+"/api/session") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	e.Shutdown()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve after Shutdown = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after Shutdown")
	}
}

func probeOK(url string) bool {
	resp, err := http.Get(url)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
