package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"narthex/web"
)

// proxyTransport attaches the profile's cookie jar to proxied requests and
// records rotated cookies back into the jar.
type proxyTransport struct {
	base      http.RoundTripper
	jar       http.CookieJar
	onCookies func(*url.URL, []*http.Cookie)
}

func (t *proxyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.jar != nil {
		for _, c := range t.jar.Cookies(req.URL) {
			req.AddCookie(c)
		}
	}
	resp, err := t.base.RoundTrip(req)
	if err == nil && resp != nil && t.jar != nil {
		if cookies := resp.Cookies(); len(cookies) > 0 {
			t.jar.SetCookies(req.URL, cookies)
			if t.onCookies != nil {
				t.onCookies(req.URL, cookies)
			}
		}
	}
	return resp, err
}

// newProxy builds the reverse proxy for one selected server.
func (m *Manager) newProxy(r *route) *httputil.ReverseProxy {
	target := r.target
	proxy := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = target.Scheme
			req.URL.Host = target.Host
			req.Host = target.Host
			// The dashboard runs on the Wails asset origin, not on the
			// server's origin. Narthex rejects cross-origin mutations, so
			// present the request as same-origin to the selected server and
			// let the jar (not the webview) carry the session cookie.
			req.Header.Del("Cookie")
			req.Header.Set("Origin", target.Scheme+"://"+target.Host)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
		},
		Transport: m.proxyTransport(r),
		ModifyResponse: func(resp *http.Response) error {
			// Session cookies live in the Go jar; never leak them into the
			// Wails origin's cookie store.
			resp.Header.Del("Set-Cookie")
			if loc := resp.Header.Get("Location"); loc != "" {
				if u, err := resp.Request.URL.Parse(loc); err == nil && u.Host == target.Host {
					resp.Header.Set("Location", u.RequestURI())
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			m.writeProxyError(w, r, err)
		},
		FlushInterval: -1,
	}
	return proxy
}

func (m *Manager) lang() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return normalizeLang(m.cfg.Language)
}

// ServeHTTP is the Wails asset handler for the whole application window.
func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/__client" || strings.HasPrefix(path, "/__client/"):
		m.serveClient(w, r)
		return
	case isLocalAsset(path):
		m.serveAsset(w, r)
		return
	case path == "/" || path == "/index.html":
		if m.activeRoute() == nil {
			// Serve the manager directly instead of redirecting: this also
			// works on mobile, where the dashboard is loaded over a custom
			// URL scheme.
			m.serveManager(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(m.indexHTML)
		return
	}

	rtr := m.activeRoute()
	if rtr == nil {
		m.writeNoServer(w, r)
		return
	}
	rtr.proxy.ServeHTTP(w, r)
}

func isLocalAsset(path string) bool {
	switch path {
	case "/app.js", "/app.css", "/i18n.js":
		return true
	}
	return strings.HasPrefix(path, "/assets/")
}

func (m *Manager) serveAsset(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/assets/backgrounds/") {
		w.Header().Set("Cache-Control", "public, max-age=2592000")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	http.FileServerFS(web.Files).ServeHTTP(w, r)
}

// writeNoServer is used before a server has been picked; HTML navigation
// goes to the connection manager, API calls get a structured 503.
func (m *Manager) writeNoServer(w http.ResponseWriter, r *http.Request) {
	msg := clientStrings(m.lang())["noActive"]
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		return
	}
	if acceptsHTML(r) {
		http.Redirect(w, r, "/__client/", http.StatusFound)
		return
	}
	http.Error(w, msg, http.StatusServiceUnavailable)
}

func (m *Manager) writeProxyError(w http.ResponseWriter, r *http.Request, err error) {
	msg := clientStrings(m.lang())["unreachable"]
	if strings.HasPrefix(r.URL.Path, "/api/") || !acceptsHTML(r) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusBadGateway)
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Narthex</title><style>body{font-family:system-ui,sans-serif;background:#0b0d12;color:#eee;display:grid;place-items:center;height:100vh;margin:0}
main{max-width:32rem;padding:2rem;text-align:center}a{color:#8ab4ff}</style></head><body><main><h1>Narthex</h1><p>%s</p><p><a href="/__client/">%s</a></p></main></body></html>`,
		html.EscapeString(msg), html.EscapeString(clientStrings(m.lang())["switchServer"]))
}

func acceptsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html") || r.Method == http.MethodGet && r.Header.Get("Accept") == ""
}

// injectClientScripts adds the per-launch CSRF token and the server switcher
// to the shared dashboard page. The dashboard itself is untouched.
func injectClientScripts(index string, token string) string {
	meta := `<meta name="narthex-client-token" content="` + token + `">` + "\n" +
		`<script src="/__client/badge.js" defer></script>` + "\n"
	index = strings.Replace(index, "</head>", meta+"</head>", 1)
	return index
}

// readManagerAsset returns one embedded manager file.
func readManagerAsset(name string) ([]byte, error) {
	return managerAssets.ReadFile("frontend/dist/" + name)
}

func contentTypeFor(name string) string {
	switch {
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	}
	return "application/octet-stream"
}

// serveClient serves the connection manager and its small static assets.
func (m *Manager) serveClient(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if !m.checkClientToken(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	if r.URL.Path == "/__client" {
		http.Redirect(w, r, "/__client/", http.StatusFound)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/__client")
	switch {
	case path == "" || path == "/" || path == "/index.html":
		m.serveManager(w, r)
	case strings.HasPrefix(path, "/api/"):
		m.serveClientAPI(w, r, path)
	case path == "/manager.css" || path == "/manager.js" || path == "/badge.js":
		b, err := readManagerAsset(strings.TrimPrefix(path, "/"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentTypeFor(path))
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(b)
	default:
		http.NotFound(w, r)
	}
}

func (m *Manager) serveManager(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(m.managerHTML)
}

func (m *Manager) checkClientToken(r *http.Request) bool {
	got := r.Header.Get("X-Narthex-Client")
	return got != "" && got == m.token
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
