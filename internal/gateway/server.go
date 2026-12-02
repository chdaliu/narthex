// Package gateway fronts an app that cannot bind a wildcard address behind a
// listener that does.
//
// DeepSeek Harness rejects wildcard binds and compares the browser Origin
// with the Host it sees, so exposing it directly to other interfaces is
// impossible in both directions: dsh refuses to listen on 0.0.0.0, and a
// plain TCP relay makes dsh answer 403 because the browser's Origin names the
// public address while the relay forwards the loopback Host. This gateway
// rewrites Host, drops Origin/Sec-Fetch-Site and injects the launch token, so
// the card gets a single wildcard entry point reachable from the LAN, a mesh
// tunnel, a port forward or a reverse proxy in front of it.
package gateway

import (
	"net"
	"net/http"
	"strconv"
	"sync"
)

// Server is the lifecycle of a gateway listener. Starting it binds the
// preferred port (falling back to a kernel-assigned ephemeral port when that
// one is occupied), stopping it closes the listener and any live connections
// so no socket or goroutine lingers.
type Server struct {
	mu   sync.Mutex
	srv  *http.Server
	ln   net.Listener
	port int
}

// Start binds hostname:preferredPort and serves handler, so the card URL
// keeps the same port across restarts. When preferredPort is 0 or already in
// use, the kernel assigns a free ephemeral port instead. It is a no-op when
// already running, returning the current port.
func (s *Server) Start(hostname string, preferredPort int, handler http.Handler) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil {
		return s.port, nil
	}
	ln, err := listen(hostname, preferredPort)
	if err != nil {
		return 0, err
	}
	tcp, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		ln.Close()
		return 0, http.ErrNotSupported
	}
	srv := &http.Server{Handler: handler}
	s.srv, s.ln, s.port = srv, ln, tcp.Port
	go func() { _ = srv.Serve(ln) }()
	return s.port, nil
}

// listen binds hostname:preferredPort, or hostname:0 when preferredPort is 0
// or unavailable.
func listen(hostname string, preferredPort int) (net.Listener, error) {
	if preferredPort > 0 {
		if ln, err := net.Listen("tcp", net.JoinHostPort(hostname, strconv.Itoa(preferredPort))); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", net.JoinHostPort(hostname, "0"))
}

// Stop closes the listener and all active connections; it is a no-op when not
// running.
func (s *Server) Stop() {
	s.mu.Lock()
	srv, ln := s.srv, s.ln
	s.srv, s.ln, s.port = nil, nil, 0
	s.mu.Unlock()
	if ln != nil {
		ln.Close()
	}
	if srv != nil {
		srv.Close()
	}
}

// Port returns the bound port, or 0 when not running.
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}
