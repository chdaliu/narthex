package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManagerLoginAPI(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/session":
			c, err := r.Cookie("narthex_session")
			json.NewEncoder(w).Encode(map[string]bool{"authed": err == nil && c.Value == "tok"})
		case "/api/login":
			var req struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
			json.NewDecoder(r.Body).Decode(&req)
			if req.Username != "narthex" || req.Password != "secret" {
				w.WriteHeader(http.StatusUnauthorized)
				io.WriteString(w, `{"error":"wrong credentials"}`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "narthex_session", Value: "tok", Path: "/"})
			io.WriteString(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	m := testManager(t)
	selectRemote(t, m, upstream.URL)
	m.mu.Lock()
	id := m.cfg.Profiles[len(m.cfg.Profiles)-1].ID
	m.mu.Unlock()

	login := func(password string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"id": id, "username": "narthex", "password": password})
		req := httptest.NewRequest("POST", "/__client/api/login", strings.NewReader(string(body)))
		req.Header.Set("X-Narthex-Client", m.token)
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, req)
		return rec
	}

	if rec := login("wrong"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d %s", rec.Code, rec.Body.String())
	}
	if rec := login("secret"); rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body.String())
	}
	req := httptest.NewRequest("GET", "/__client/api/session", nil)
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, req)
	var sess map[string]bool
	json.Unmarshal(rec.Body.Bytes(), &sess)
	if !sess["authed"] {
		t.Fatalf("session after login = %s", rec.Body.String())
	}
}
