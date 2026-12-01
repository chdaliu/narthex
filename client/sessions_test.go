package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionStoreEncryptedRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err := os.MkdirAll(filepath.Join(home, ".config", "narthex"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := loadSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	s.record("p1", "http://server:9090", []*http.Cookie{{Name: "narthex_session", Value: "tok", Path: "/", HttpOnly: true}})

	// The file must not contain the cookie in plaintext.
	blob, err := os.ReadFile(sessionsPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(blob) == "" || contains(string(blob), "tok") {
		t.Fatalf("session file is not encrypted: %q", blob)
	}

	loaded, err := loadSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	jar := loaded.jar("p1")
	u, _ := url.Parse("http://server:9090/api/cards")
	jar.SetCookies(u, nil) // no-op; ensure jar is usable
	cookies := jar.Cookies(u)
	if len(cookies) != 1 || cookies[0].Name != "narthex_session" || cookies[0].Value != "tok" {
		t.Fatalf("restored cookies = %v", cookies)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
