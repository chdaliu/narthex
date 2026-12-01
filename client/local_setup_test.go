//go:build darwin || linux

package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"narthex/internal/store"
)

func stringsReader(s string) *strings.Reader { return strings.NewReader(s) }

func freeClientPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestLocalSetupAndReconfigure(t *testing.T) {
	m := testManager(t)
	port := freeClientPort(t)
	res, err := m.SetupLocal(LocalSetup{Port: port, LAN: false, Username: "admin", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "http://127.0.0.1:" + strconv.Itoa(port); res.URL != want {
		t.Fatalf("setup URL = %q, want %q", res.URL, want)
	}
	cfg, err := store.LoadConfig(serverConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != port || cfg.Hostname != "127.0.0.1" {
		t.Fatalf("server config = %+v", cfg)
	}
	info := m.localInfo()
	if !info.Configured || !info.Running || info.Username != "admin" {
		t.Fatalf("local info = %+v", info)
	}

	// The embedded client gets an auto-session, so the dashboard opens
	// without asking for the password again.
	rec := httptest.NewRecorder()
	m.handleSession(rec)
	var sess map[string]bool
	json.Unmarshal(rec.Body.Bytes(), &sess)
	if !sess["authed"] {
		t.Fatalf("embedded session = %s", rec.Body.String())
	}

	// Reconfigure on a new port without a password: the existing password
	// must be preserved.
	next := freeClientPort(t)
	if _, err := m.SetupLocal(LocalSetup{Port: next, LAN: false, Username: "admin"}); err != nil {
		t.Fatal(err)
	}
	if probeServer("http://127.0.0.1:"+strconv.Itoa(port), false) {
		t.Fatal("old port still answers after reconfigure")
	}
	resp, err := http.Post("http://127.0.0.1:"+strconv.Itoa(next)+"/api/login", "application/json", stringsReader(`{"username":"admin","password":"secret123"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login after reconfigure = %d", resp.StatusCode)
	}
}

func TestLocalSetupGeneratesPassword(t *testing.T) {
	m := testManager(t)
	port := freeClientPort(t)
	res, err := m.SetupLocal(LocalSetup{Port: port, LAN: false, Username: "narthex"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Password) < 6 {
		t.Fatalf("generated password = %q", res.Password)
	}
	resp, err := http.Post("http://127.0.0.1:"+strconv.Itoa(port)+"/api/login", "application/json",
		stringsReader(`{"username":"narthex","password":"`+res.Password+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login with generated password = %d", resp.StatusCode)
	}
}

func TestLocalSetupRejectsBusyPort(t *testing.T) {
	m := testManager(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if _, err := m.SetupLocal(LocalSetup{Port: port, Username: "narthex", Password: "secret123"}); err == nil {
		t.Fatal("setup on a busy port should fail")
	}
	if _, err := store.LoadConfig(filepath.Join(store.Dir(), store.ConfigFile)); err == nil {
		t.Fatal("failed setup should not leave a config")
	}
}

func TestLocalSetupLAN(t *testing.T) {
	m := testManager(t)
	port := freeClientPort(t)
	res, err := m.SetupLocal(LocalSetup{Port: port, LAN: true, Username: "narthex", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := store.LoadConfig(serverConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Hostname != "0.0.0.0" {
		t.Fatalf("LAN hostname = %q", cfg.Hostname)
	}
	if !probeServer(res.URL, false) {
		t.Fatalf("LAN service not reachable at %s", res.URL)
	}
}

func TestCloseKeepsLocalActive(t *testing.T) {
	m := testManager(t)
	port := freeClientPort(t)
	if _, err := m.SetupLocal(LocalSetup{Port: port, LAN: false, Username: "narthex", Password: "secret123"}); err != nil {
		t.Fatal(err)
	}
	m.Close()

	m2, err := NewManager()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.Close)
	m2.Bootstrap()
	info := m2.localInfo()
	if !info.Running || !info.Configured {
		t.Fatalf("local service did not restart after close: %+v", info)
	}
}
