package gateway_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"narthex/internal/gateway"
	"narthex/internal/i18n"
)

func TestDeepseekRedirectsUnauthenticated(t *testing.T) {
	h := gateway.DeepseekHandler(testConfig(), func() i18n.Lang { return i18n.EN },
		func() (gateway.DeepseekTarget, bool) { return gateway.DeepseekTarget{}, false })

	res := doGet(t, h, "", "192.168.1.9:26102")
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

	res := doGet(t, h, sessionCookie(), "127.0.0.1:26102")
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
	var gotToken, gotOrigin, gotCookie, gotHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.URL.Query().Get("token")
		gotOrigin = r.Header.Get("Origin")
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
	req.AddCookie(&http.Cookie{Name: "narthex_session", Value: sessionCookie()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotToken != "launch-token" {
		t.Fatalf("upstream token = %q, want launch-token", gotToken)
	}
	if gotOrigin != "" {
		t.Fatalf("Origin must be stripped, got %q", gotOrigin)
	}
	if strings.Contains(gotCookie, "narthex_session") {
		t.Fatalf("narthex session cookie leaked upstream: %q", gotCookie)
	}
	if gotHost != hostOf(upstream) {
		t.Fatalf("upstream Host = %q, want %q", gotHost, hostOf(upstream))
	}
}

func TestDeepseekPreservesDshCookie(t *testing.T) {
	var gotCookie string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		w.Write([]byte("harness"))
	}))
	defer upstream.Close()

	h := gateway.DeepseekHandler(testConfig(), func() i18n.Lang { return i18n.EN },
		func() (gateway.DeepseekTarget, bool) {
			return gateway.DeepseekTarget{Addr: hostOf(upstream), Token: "launch-token"}, true
		})

	req := httptest.NewRequest("GET", "http://127.0.0.1:26102/", nil)
	req.Host = "127.0.0.1:26102"
	req.AddCookie(&http.Cookie{Name: "narthex_session", Value: sessionCookie()})
	req.AddCookie(&http.Cookie{Name: "dsh-auth-abc", Value: "keep-me"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.Contains(gotCookie, "narthex_session") {
		t.Fatalf("narthex session cookie leaked upstream: %q", gotCookie)
	}
	if !strings.Contains(gotCookie, "dsh-auth-abc=keep-me") {
		t.Fatalf("dsh session cookie must be preserved, got %q", gotCookie)
	}
}

func TestDeepseekSkipsTokenOnceSignedIn(t *testing.T) {
	var gotToken string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	req.AddCookie(&http.Cookie{Name: "narthex_session", Value: sessionCookie()})
	req.AddCookie(&http.Cookie{Name: "dsh-auth-abc", Value: "signed-in"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotToken != "" {
		t.Fatalf("signed-in request must not receive another token, got %q", gotToken)
	}
}

func TestDeepseekBadGatewayWhenUpstreamDown(t *testing.T) {
	h := gateway.DeepseekHandler(testConfig(), func() i18n.Lang { return i18n.EN },
		func() (gateway.DeepseekTarget, bool) {
			return gateway.DeepseekTarget{Addr: "127.0.0.1:1", Token: "x"}, true
		})

	res := doGet(t, h, sessionCookie(), "127.0.0.1:26102")
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", res.StatusCode)
	}
}
