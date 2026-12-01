package main

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"narthex/internal/secretbox"
	"narthex/internal/store"
)

// cookieRecord is the serialisable subset of http.Cookie. Session cookies
// carry their own signed expiry, so a record without Expires is still
// bounded by the server.
type cookieRecord struct {
	URL      string    `json:"url"`
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Path     string    `json:"path,omitempty"`
	Domain   string    `json:"domain,omitempty"`
	Expires  time.Time `json:"expires,omitempty"`
	Secure   bool      `json:"secure,omitempty"`
	HTTPOnly bool      `json:"httpOnly,omitempty"`
}

type sessionData struct {
	Profiles map[string][]cookieRecord `json:"profiles"`
}

// sessionStore persists one cookie jar per server profile. The file is
// encrypted with a random per-installation key stored next to it (0600), so
// the dashboard session is not readable as plaintext at rest.
type sessionStore struct {
	mu   sync.Mutex
	key  string
	path string
	data sessionData
}

func sessionsPath() string   { return filepath.Join(clientDir(), "client-sessions.json") }
func sessionKeyPath() string { return filepath.Join(clientDir(), "client.key") }

func loadSessionStore() (*sessionStore, error) {
	key, err := loadOrCreateKey()
	if err != nil {
		return nil, err
	}
	s := &sessionStore{key: key, path: sessionsPath(), data: sessionData{Profiles: map[string][]cookieRecord{}}}
	blob, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	plain, err := secretbox.Decrypt(key, string(blob))
	if err != nil {
		// A lost key makes old sessions useless; start clean rather than
		// failing the whole client.
		return s, nil
	}
	_ = json.Unmarshal([]byte(plain), &s.data)
	if s.data.Profiles == nil {
		s.data.Profiles = map[string][]cookieRecord{}
	}
	return s, nil
}

func loadOrCreateKey() (string, error) {
	b, err := os.ReadFile(sessionKeyPath())
	if err == nil && len(b) >= 32 {
		return string(b), nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := store.EnsureDir(clientDir()); err != nil {
		return "", err
	}
	key := store.RandomID(32)
	if err := os.WriteFile(sessionKeyPath(), []byte(key), 0o600); err != nil {
		return "", err
	}
	return key, nil
}

// jar builds a fresh cookiejar seeded with the saved cookies of a profile.
func (s *sessionStore) jar(profileID string) http.CookieJar {
	s.mu.Lock()
	defer s.mu.Unlock()
	jar, _ := cookiejar.New(nil)
	for _, rec := range s.data.Profiles[profileID] {
		u, err := url.Parse(rec.URL)
		if err != nil || u.Host == "" {
			continue
		}
		jar.SetCookies(u, []*http.Cookie{{
			Name:     rec.Name,
			Value:    rec.Value,
			Path:     rec.Path,
			Domain:   rec.Domain,
			Expires:  rec.Expires,
			Secure:   rec.Secure,
			HttpOnly: rec.HTTPOnly,
		}})
	}
	return jar
}

// record merges the Set-Cookie values of one response into a profile.
func (s *sessionStore) record(profileID, rawURL string, cookies []*http.Cookie) {
	if len(cookies) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Profiles == nil {
		s.data.Profiles = map[string][]cookieRecord{}
	}
	records := s.data.Profiles[profileID]
	now := time.Now()
	for _, c := range cookies {
		// Delete matching records first so logout wins over a stale value.
		out := records[:0]
		for _, rec := range records {
			if rec.Name == c.Name && rec.Domain == c.Domain && rec.Path == c.Path {
				continue
			}
			if !rec.Expires.IsZero() && rec.Expires.Before(now) {
				continue
			}
			out = append(out, rec)
		}
		records = out
		if c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(now)) {
			continue
		}
		records = append(records, cookieRecord{
			URL:      rawURL,
			Name:     c.Name,
			Value:    c.Value,
			Path:     c.Path,
			Domain:   c.Domain,
			Expires:  c.Expires,
			Secure:   c.Secure,
			HTTPOnly: c.HttpOnly,
		})
	}
	s.data.Profiles[profileID] = records
	s.flushLocked()
}

// setCookie stores a single cookie, used for the embedded local engine's
// session token.
func (s *sessionStore) setCookie(profileID, rawURL, name, value string, expires time.Time) {
	s.record(profileID, rawURL, []*http.Cookie{{Name: name, Value: value, Path: "/", Expires: expires, HttpOnly: true}})
}

func (s *sessionStore) clear(profileID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data.Profiles, profileID)
	s.flushLocked()
}

func (s *sessionStore) flushLocked() {
	b, err := json.Marshal(s.data)
	if err != nil {
		return
	}
	blob, err := secretbox.Encrypt(s.key, string(b))
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(blob), 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, s.path); err != nil {
		os.Remove(tmp)
	}
}
