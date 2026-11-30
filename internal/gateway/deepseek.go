package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"narthex/internal/auth"
	"narthex/internal/i18n"
	"narthex/internal/store"
)

// DeepseekTarget is the running DeepSeek Harness upstream. Token is the
// per-process launch token the CLI printed; the gateway injects it into the
// index request so the browser never needs the app's own login page.
type DeepseekTarget struct {
	// Addr is the loopback host:port of the dsh web server.
	Addr string
	// Token is the launch token from the dsh log (empty until printed).
	Token string
}

type deepseekTargetKey struct{}

// DeepseekHandler returns the DeepSeek Harness reverse proxy. Like opencode
// and GitVelo it runs on a dedicated listener: the dsh web UI serves its SPA
// from root-absolute paths, and a same-origin prefix would break its assets.
//
// dsh binds loopback only (it rejects wildcard binds) and requires a random
// per-process launch token for the first index request. The gateway is the
// authentication boundary: requests must carry a valid narthex session, the
// narthex cookie is never forwarded, and the launch token is injected
// server-side. dsh's own browser-session cookie is preserved so follow-up
// API and WebSocket requests stay authenticated.
//
// dsh's browser-trust fence compares the Origin header with the Host it sees.
// The gateway rewrites Host to the loopback upstream, so Origin and
// Sec-Fetch-Site are dropped before forwarding; a browser opened through the
// gateway would otherwise be answered 403 on /api.
func DeepseekHandler(cfg *store.Config, lang func() i18n.Lang, target func() (DeepseekTarget, bool)) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			t, _ := pr.In.Context().Value(deepseekTargetKey{}).(DeepseekTarget)
			pr.SetURL(&url.URL{Scheme: "http", Host: t.Addr})
			pr.Out.Host = t.Addr
			pr.SetXForwarded()
			pr.Out.Header.Del("Origin")
			pr.Out.Header.Del("Sec-Fetch-Site")
			stripCookie(pr.Out.Header, auth.SessionCookieName)
			if t.Token != "" && isDeepseekIndex(pr.Out.URL.Path) && !hasCookiePrefix(pr.Out.Header, deepseekAuthCookiePrefix) {
				q := pr.Out.URL.Query()
				q.Set("token", t.Token)
				pr.Out.URL.RawQuery = q.Encode()
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			io.WriteString(w, i18n.T(lang(), "err.deepseekGatewayUnavailable"))
		},
		// Flush immediately so the dsh event stream and WebSocket upgrades
		// are not buffered.
		FlushInterval: -1,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.Verify(cfg.SessionSecret, cookieValue(r)); !ok {
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, dashboardURL(r, cfg), http.StatusFound)
			return
		}
		t, ok := target()
		if !ok || t.Addr == "" {
			writeStoppedPage(w, lang(), dashboardURL(r, cfg), "gateway.deepseekStoppedTitle", "gateway.deepseekStoppedBody")
			return
		}
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), deepseekTargetKey{}, t)))
	})
}

// deepseekAuthCookiePrefix is the name prefix of dsh's signed browser-session
// cookies (one per authority).
const deepseekAuthCookiePrefix = "dsh-auth-"

// isDeepseekIndex reports whether path is the app's index document, the only
// request that accepts the launch token query.
func isDeepseekIndex(path string) bool {
	return path == "/" || path == "/index.html"
}

// stripCookie removes the cookie named name from the raw Cookie header while
// preserving every other cookie (dsh's own session cookie must reach the
// upstream).
func stripCookie(h http.Header, name string) {
	values := h.Values("Cookie")
	if len(values) == 0 {
		return
	}
	var kept []string
	for _, line := range values {
		for _, part := range strings.Split(line, ";") {
			part = strings.TrimSpace(part)
			if part == "" || strings.HasPrefix(part, name+"=") {
				continue
			}
			kept = append(kept, part)
		}
	}
	if len(kept) == 0 {
		h.Del("Cookie")
		return
	}
	h.Set("Cookie", strings.Join(kept, "; "))
}

// hasCookiePrefix reports whether the Cookie header carries a cookie whose
// name starts with prefix.
func hasCookiePrefix(h http.Header, prefix string) bool {
	for _, line := range h.Values("Cookie") {
		for _, part := range strings.Split(line, ";") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, prefix) {
				return true
			}
		}
	}
	return false
}
