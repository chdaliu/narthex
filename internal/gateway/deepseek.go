package gateway

import (
	"context"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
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

// DeepseekHandler returns the DeepSeek Harness reverse proxy. It runs on a
// dedicated listener: the dsh web UI serves its SPA from root-absolute paths,
// and a same-origin prefix would break its assets.
//
// dsh binds one concrete address only (it rejects wildcard binds) and
// requires a random per-process launch token for the first index request. The
// gateway is the authentication boundary: requests must carry a valid narthex
// session, the narthex cookie is never forwarded, and the launch token is
// injected server-side. dsh's own browser-session cookie is preserved so
// follow-up API and WebSocket requests stay authenticated.
//
// dsh's browser-trust fence compares the Origin header with the Host it sees.
// The gateway rewrites Host to the upstream, so Origin and Sec-Fetch-Site are
// dropped before forwarding; a browser opened through the gateway would
// otherwise be answered 403 on /api.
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
		// Flush immediately so the dsh event stream and WebSocket upgrades are
		// not buffered.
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

// writeStoppedPage answers an authenticated visitor when the proxied app is
// gone (stopped, crashed or not started yet) with a small page that bounces
// back to the narthex dashboard, so a stale tab never lands on a blank
// connection-refused page.
func writeStoppedPage(w http.ResponseWriter, lang i18n.Lang, dash, titleKey, bodyKey string) {
	title := i18n.T(lang, titleKey)
	body := i18n.T(lang, bodyKey)
	link := i18n.T(lang, "gateway.backToDashboard")
	safeDash := html.EscapeString(dash)
	page := "<!doctype html><html lang=\"" + html.EscapeString(string(lang)) + "\">" +
		"<head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">" +
		"<meta http-equiv=\"refresh\" content=\"3;url=" + safeDash + "\">" +
		"<title>" + html.EscapeString(title) + "</title></head>" +
		"<body style=\"margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;" +
		"background:#0b0d12;color:#e7e9ee;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif\">" +
		"<main style=\"text-align:center;padding:24px\"><h1 style=\"font-size:18px;font-weight:600\">" +
		html.EscapeString(title) + "</h1><p style=\"color:#9aa0ac\">" + html.EscapeString(body) + "</p>" +
		"<p><a style=\"color:#7aa2ff\" href=\"" + safeDash + "\">" + html.EscapeString(link) + "</a></p></main></body></html>"
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusServiceUnavailable)
	io.WriteString(w, page)
}

func cookieValue(r *http.Request) string {
	c, err := r.Cookie(auth.SessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// dashboardURL points the browser back at the narthex dashboard (and its login
// page). It honors the configured internal address, else the request host,
// following the same rules as the card "Open" URLs.
func dashboardURL(r *http.Request, cfg *store.Config) string {
	if addr := strings.TrimSpace(cfg.InternalAddress); addr != "" {
		addr = strings.TrimPrefix(addr, "http://")
		addr = strings.TrimPrefix(addr, "https://")
		addr = strings.TrimSuffix(addr, "/")
		if _, _, err := net.SplitHostPort(addr); err == nil {
			return "http://" + addr + "/"
		}
		return "http://" + net.JoinHostPort(addr, strconv.Itoa(cfg.Port)) + "/"
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(cfg.Port)) + "/"
}
