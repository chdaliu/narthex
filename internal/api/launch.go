package api

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"narthex/internal/auth"
	"narthex/internal/i18n"
	"narthex/internal/store"
)

// launchTicketTTL bounds how long a browser hand-off URL stays valid.
const launchTicketTTL = 2 * time.Minute

// launchTicket is a single-use, short-lived bridge from the native client
// to the system browser: the claim request exchanges it for a normal
// session cookie and redirects to the running app.
type launchTicket struct {
	target  string
	expires time.Time
}

// HandleCreateLaunch mints a browser hand-off URL for one running card.
// The native client calls it through its authenticated API proxy and opens
// the returned URL with the system browser; the app's own gateway then
// sees the session cookie set by the claim endpoint.
func (s *Service) HandleCreateLaunch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CardID string `json:"cardId"`
	}
	if err := readJSON(r, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "err.invalidRequest")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	var card *store.Card
	for i := range s.State.Cards {
		if s.State.Cards[i].ID == req.CardID {
			card = &s.State.Cards[i]
			break
		}
	}
	if card == nil {
		s.writeError(w, http.StatusNotFound, "err.cardNotFound")
		return
	}
	status := s.Backend.Status(card.Kind, card.PID, card.Port)
	if !status.Alive {
		s.writeError(w, http.StatusConflict, "err.launchNotRunning")
		return
	}
	proxy := proxyCapable(card.Kind) && !card.DisableProxy
	target := s.instanceURL(r.Host, *card, proxy)
	if target == "" {
		s.writeError(w, http.StatusConflict, "err.launchUnavailable")
		return
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if strings.HasPrefix(target, "/") {
		target = scheme + "://" + r.Host + target
	}
	if u, err := url.Parse(target); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		s.writeError(w, http.StatusConflict, "err.launchUnavailable")
		return
	}

	now := time.Now()
	for id, t := range s.launchTickets {
		if now.After(t.expires) {
			delete(s.launchTickets, id)
		}
	}
	ticket := store.RandomID(24)
	s.launchTickets[ticket] = launchTicket{target: target, expires: now.Add(launchTicketTTL)}

	claim := scheme + "://" + r.Host + "/api/launch/claim?ticket=" + url.QueryEscape(ticket)
	WriteJSON(w, http.StatusOK, map[string]string{"url": claim})
}

// HandleClaimLaunch is the unauthenticated browser side of the hand-off:
// it consumes a ticket, issues a normal session cookie and redirects to the
// app. Tickets are single-use, so a copied URL is useless after the first
// open.
func (s *Service) HandleClaimLaunch(w http.ResponseWriter, r *http.Request) {
	ticket := r.URL.Query().Get("ticket")
	now := time.Now()
	s.mu.Lock()
	t, ok := s.launchTickets[ticket]
	if ok {
		delete(s.launchTickets, ticket)
	}
	s.mu.Unlock()

	w.Header().Set("Cache-Control", "no-store")
	if !ok || ticket == "" || now.After(t.expires) {
		http.Error(w, i18n.T(s.Lang(), "err.launchExpired"), http.StatusUnauthorized)
		return
	}
	ttl := s.sessionTTL()
	token := auth.Sign(s.Config.SessionSecret, store.RandomID(12), time.Now().Add(ttl).Unix())
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, t.target, http.StatusFound)
}
