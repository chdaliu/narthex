package gateway_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"narthex/internal/auth"
	"narthex/internal/gateway"
	"narthex/internal/i18n"
	"narthex/internal/store"
)

func testConfig() *store.Config {
	return &store.Config{Port: 9090, SessionSecret: "s3cr3t"}
}

func sessionCookie() string {
	return auth.Sign("s3cr3t", "sess", time.Now().Add(time.Hour).Unix())
}

func hostOf(ts *httptest.Server) string {
	return strings.TrimPrefix(ts.URL, "http://")
}

func doGet(t *testing.T, h http.Handler, cookie, host, path string) *http.Response {
	t.Helper()
	req := httptest.NewRequest("GET", "http://"+host+path, nil)
	req.Host = host
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func TestDeepseekRedirectsUnauthenticated(t *testing.T) {
	h := gateway.DeepseekHandler(testConfig(), func() i18n.Lang { return i18n.EN },
		func() (gateway.DeepseekTarget, bool) { return gateway.DeepseekTarget{}, false })

	res := doGet(t, h, "", "192.168.1.9:26102", "/")
	if res.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", res.StatusCode)
	}
	if loc := res.Header.Get("Location"); loc != "http://192.168.1.9:9090/" {
		t.Fatalf("redirect = %q", loc)
	}
}

func TestDeepseekStoppedPage(t *testing.T) {
	h := gateway.DeepseekHandler(testConfig(), func() i18n.Lang { return i18n.ZHCN },
		func() (gateway.DeepseekTarget, bool) { return gateway.DeepseekTarget{}, false })

	res := doGet(t, h, sessionCookie(), "127.0.0.1:26102", "/")
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.StatusCode)
	}
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), "DeepSeek Harness 未运行") {
		t.Fatalf("stopped page not localized: %s", body)
	}
	if !strings.Contains(string(body), "http://127.0.0.1:9090/") {
		t.Fatalf("stopped page missing dashboard link: %s", body)
	}
}

func TestDeepseekInjectsTokenAndStripsBrowserTrust(t *testing.T) {
	var gotToken, gotOrigin, gotCookie, gotHost, gotSite string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.URL.Query().Get("token")
		gotOrigin = r.Header.Get("Origin")
		gotSite = r.Header.Get("Sec-Fetch-Site")
		gotCookie = r.Header.Get("Cookie")
		gotHost = r.Host
		w.Write([]byte("harness"))
	}))
	defer upstream.Close()

	h := gateway.DeepseekHandler(testConfig(), func() i18n.Lang { return i18n.EN },
		func() (gateway.DeepseekTarget, bool) {
			return gateway.DeepseekTarget{Addr: hostOf(upstream), Token: "launch-token"}, true
		})

	req := httptest.NewRequest("GET", "http://127.0.0.1:26102/", nil)
	req.Host = "127.0.0.1:26102"
	req.Header.Set("Origin", "http://127.0.0.1:26102")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessionCookie()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotToken != "launch-token" {
		t.Fatalf("upstream token = %q, want launch-token", gotToken)
	}
	if gotOrigin != "" || gotSite != "" {
		t.Fatalf("browser-trust headers must be stripped, got Origin=%q Sec-Fetch-Site=%q", gotOrigin, gotSite)
	}
	if strings.Contains(gotCookie, auth.SessionCookieName) {
		t.Fatalf("narthex session cookie leaked upstream: %q", gotCookie)
	}
	if gotHost != hostOf(upstream) {
		t.Fatalf("upstream Host = %q, want %q", gotHost, hostOf(upstream))
	}
}

func TestDeepseekPreservesDshCookieAndSkipsToken(t *testing.T) {
	var gotCookie, gotToken string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		gotToken = r.URL.Query().Get("token")
		w.Write([]byte("harness"))
	}))
	defer upstream.Close()

	h := gateway.DeepseekHandler(testConfig(), func() i18n.Lang { return i18n.EN },
		func() (gateway.DeepseekTarget, bool) {
			return gateway.DeepseekTarget{Addr: hostOf(upstream), Token: "launch-token"}, true
		})

	req := httptest.NewRequest("GET", "http://127.0.0.1:26102/", nil)
	req.Host = "127.0.0.1:26102"
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessionCookie()})
	req.AddCookie(&http.Cookie{Name: "dsh-auth-abc", Value: "signed-in"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.Contains(gotCookie, auth.SessionCookieName) {
		t.Fatalf("narthex session cookie leaked upstream: %q", gotCookie)
	}
	if !strings.Contains(gotCookie, "dsh-auth-abc=signed-in") {
		t.Fatalf("dsh session cookie must be preserved, got %q", gotCookie)
	}
	if gotToken != "" {
		t.Fatalf("signed-in request must not receive another token, got %q", gotToken)
	}
}
