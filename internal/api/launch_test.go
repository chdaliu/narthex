package api_test

import (
	"net/http"
	"strings"
	"testing"

	"narthex/internal/api"
	"narthex/internal/store"
)

func TestLaunchHandoff(t *testing.T) {
	env := newTestEnvFull(t, nil, func(s *api.Service) {
		comfyInstalled(s, t.TempDir())
	})
	cookie := loginCookie(t, env.base, testPassword)

	res, m := doReq(t, "POST", env.base+"/api/cards", cookie, map[string]any{"kind": store.KindComfyUI})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create = %d %v", res.StatusCode, m)
	}
	id := cardID(t, m)

	// A stopped card has nothing to open.
	res, m = doReq(t, "POST", env.base+"/api/launch", cookie, map[string]any{"cardId": id})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("launch stopped card = %d %v, want 409", res.StatusCode, m)
	}
	if res, _ = doReq(t, "POST", env.base+"/api/launch", cookie, map[string]any{"cardId": "missing"}); res.StatusCode != http.StatusNotFound {
		t.Fatalf("launch unknown card = %d, want 404", res.StatusCode)
	}

	// The endpoint itself is protected.
	if res, _ = doReq(t, "POST", env.base+"/api/launch", "", map[string]any{"cardId": id}); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated launch = %d, want 401", res.StatusCode)
	}

	if res, m = doReq(t, "POST", env.base+"/api/cards/"+id+"/start", cookie, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("start = %d %v", res.StatusCode, m)
	}
	res, m = doReq(t, "POST", env.base+"/api/launch", cookie, map[string]any{"cardId": id})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("launch = %d %v", res.StatusCode, m)
	}
	launchURL, _ := m["url"].(string)
	if !strings.Contains(launchURL, "/api/launch/claim?ticket=") || !strings.HasPrefix(launchURL, env.base) {
		t.Fatalf("launch url = %q", launchURL)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(launchURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("claim = %d, want 302", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "http://127.0.0.1:8000/" {
		t.Fatalf("claim location = %q", loc)
	}
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "narthex_session" {
			session = c
		}
	}
	if session == nil || session.Value == "" {
		t.Fatal("claim did not set a session cookie")
	}

	// The issued session is a normal one.
	res, _ = doReq(t, "GET", env.base+"/api/cards", session.Name+"="+session.Value, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("claim session rejected: %d", res.StatusCode)
	}

	// Tickets are single-use.
	resp2, err := client.Get(launchURL)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replayed claim = %d, want 401", resp2.StatusCode)
	}
}
