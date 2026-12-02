package api

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"narthex/internal/auth"
	"narthex/internal/autostart"
	"narthex/internal/gateway"
	"narthex/internal/i18n"
	"narthex/internal/netutil"
	"narthex/internal/procman"
	"narthex/internal/secretbox"
	"narthex/internal/store"
	"narthex/web"
)

// Service owns the runtime state shared by all handlers.
type Service struct {
	mu      sync.Mutex
	Dir     string // config directory (contains config.json, state.json, logs/)
	Config  *store.Config
	State   *store.State
	Backend procman.Backend
	Limiter *auth.RateLimiter
	// ComfyUIAppDir returns the Comfy Desktop.app bundle directory, or ""
	// when the desktop app is not installed. Defaults to
	// procman.DetectComfyUIApp; overridable in tests.
	ComfyUIAppDir func() string
	// ComfyUIDirs returns the code directories of the ComfyUI Desktop
	// managed installs. Defaults to procman.DetectComfyUIInstalls;
	// overridable in tests.
	ComfyUIDirs func() []string
	// OpencodeBin returns the path to the opencode CLI, or "" when it is
	// not installed. Defaults to procman.DetectOpencode; overridable in
	// tests.
	OpencodeBin func() string
	// MdbookBin returns the path to the mdbook CLI, or "" when it is not
	// installed. Defaults to procman.DetectMdbook; overridable in tests.
	MdbookBin func() string
	// MdbookProjects returns the mdBook projects found under the given
	// directories. Defaults to procman.DetectMdbookProjects; overridable
	// in tests.
	MdbookProjects func(dirs []string) []procman.MdbookProject
	// MdbookCreate creates a new mdBook project <name> inside parent using
	// the mdbook CLI. Defaults to a wrapper around
	// procman.CreateMdbookProject; overridable in tests.
	MdbookCreate func(parent, name string) error
	// GitveloBin returns the path to the GitVelo CLI (`gitvelo`), or ""
	// when it is not installed. Defaults to procman.DetectGitvelo;
	// overridable in tests.
	GitveloBin func() string
	// VscodeBin returns the path to the VS Code CLI (`code`), or "" when it
	// is not installed. Defaults to procman.DetectVSCode; overridable in
	// tests.
	VscodeBin func() string
	// VscodiumBin returns the path to the VSCodium CLI (`codium`), or ""
	// when it is not installed. Defaults to procman.DetectVSCodium;
	// overridable in tests.
	VscodiumBin func() string
	// DeepseekBin returns the path to the DeepSeek Harness CLI (`dsh`), or
	// "" when it is not installed. Defaults to procman.DetectDeepseek;
	// overridable in tests.
	DeepseekBin func() string
	// BrewManaged reports whether a `brew services` job for narthex is
	// installed. Defaults to autostart.BrewManaged; overridable in tests.
	BrewManaged func() bool
	// Username is the decrypted login username (plaintext in memory only).
	Username string
	// AutostartDisabled hides/disables the launchd auto-start toggle. The
	// client's embedded service sets it because the executable is the GUI
	// app, not the `narthex serve` CLI.
	AutostartDisabled bool
	// Restart restarts the narthex process (re-exec or launchd kickstart).
	// nil means the feature is unavailable and /api/restart answers 501.
	// Wired up in cmd/narthex; overridable in tests.
	Restart func()
	// RestartDelay is how long HandleRestart waits after writing the
	// response before invoking Restart, so the client receives the 200
	// first. Defaults to 500ms.
	RestartDelay time.Duration
	// BootID identifies this process incarnation; it changes on every
	// restart so the UI can tell the new process apart from the old one.
	BootID string
	// GatewayPort is the port the opencode reverse-proxy gateway listens
	// on; 0 until the listener is bound. It is bound for the whole serve
	// lifetime so a stale tab always gets an HTTP answer. Managed by
	// reconcileGateway and wired up in cmd/narthex.
	GatewayPort int
	// GatewayHandler builds the opencode gateway handler; injected in
	// cmd/narthex. When nil (tests), the gateway lifecycle is a no-op.
	GatewayHandler func() http.Handler
	// gw is the opencode gateway listener, bound for the serve lifetime.
	gw gateway.Server
	// gwWanted is the desired gateway port at the time the listener was
	// bound; a difference from the configured port marks a pending change
	// that is applied once the opencode card is restarted.
	gwWanted int
	// GitveloGatewayPort is the port the gitvelo reverse-proxy gateway
	// listens on; 0 until the listener is bound. Like GatewayPort it stays
	// bound for the whole serve lifetime.
	GitveloGatewayPort int
	// GitveloGatewayHandler builds the gitvelo gateway handler; injected
	// in cmd/narthex. When nil (tests), its lifecycle is a no-op.
	GitveloGatewayHandler func() http.Handler
	// gv is the gitvelo gateway listener, bound for the serve lifetime.
	gv gateway.Server
	// gvWanted mirrors gwWanted for the gitvelo gateway.
	gvWanted int
	// DeepseekGatewayPort is the port the DeepSeek Harness reverse-proxy
	// gateway listens on; 0 until the listener is bound.
	DeepseekGatewayPort int
	// DeepseekGatewayHandler builds the DeepSeek Harness gateway handler;
	// injected in cmd/narthex. When nil (tests), its lifecycle is a no-op.
	DeepseekGatewayHandler func() http.Handler
	// ds is the DeepSeek Harness gateway listener.
	ds gateway.Server
	// dsWanted mirrors gwWanted for the DeepSeek Harness gateway.
	dsWanted int
	// deepseekTokens caches the per-process launch token parsed from the
	// card log, keyed by card ID. dsh regenerates it on every start.
	deepseekTokens map[string]string
	// deepseekLogOffsets records the log size before the current instance
	// started so a restarted card never reuses the previous token.
	deepseekLogOffsets map[string]int64
	// launchTickets are short-lived, single-use hand-offs that let the
	// desktop/mobile client open a running card in the system browser with
	// an authenticated session (see HandleCreateLaunch).
	launchTickets map[string]launchTicket
	// CustomGatewayHandler builds the authenticated gateway handler for one
	// custom card (dedicated listener). Injected in cmd/narthex; nil in
	// tests disables custom gateway lifecycle.
	CustomGatewayHandler func(id string) http.Handler
	// customGateways holds the dedicated gateway listeners of custom cards
	// in gateway proxy mode, keyed by card ID, bound for the serve lifetime.
	customGateways map[string]*gateway.Server
	// customGatewayWanted records the preferred port each custom gateway
	// was bound for, so config changes can be applied on restart.
	customGatewayWanted map[string]int
	// installs tracks in-flight and finished install runs of custom cards.
	installs map[string]*installRun
	// updates tracks in-flight and finished update runs of any card.
	updates map[string]*installRun
	// lastErrors holds the last start/install error shown on a card.
	lastErrors map[string]string
	// autoInstallFailed prevents an automatic install from being retried on
	// every start after it failed, until a manual install or an edit clears
	// it.
	autoInstallFailed map[string]bool
	// installSem serializes install commands so package managers never run
	// concurrently.
	installSem chan struct{}
	// RunInstall executes an install command. Defaults to
	// procman.RunInstall; overridable in tests.
	RunInstall func(ctx context.Context, command, dir, logPath string, pathDirs []string) error
}

// NewService builds a Service. State and config are already loaded by the
// caller and remain owned by it.
func NewService(dir string, cfg *store.Config, state *store.State, backend procman.Backend, username string) *Service {
	def := store.DefaultConfig()
	if cfg.Custom.Hostname == "" {
		cfg.Custom.Hostname = def.Custom.Hostname
	}
	if cfg.Custom.PortRange == [2]int{0, 0} {
		cfg.Custom.PortRange = def.Custom.PortRange
	}
	if cfg.Custom.GatewayPortRange == [2]int{0, 0} {
		cfg.Custom.GatewayPortRange = def.Custom.GatewayPortRange
	}
	return &Service{
		Dir:            dir,
		Config:         cfg,
		State:          state,
		Backend:        backend,
		Limiter:        auth.NewRateLimiter(5, time.Minute),
		ComfyUIAppDir:  procman.DetectComfyUIApp,
		ComfyUIDirs:    procman.DetectComfyUIInstalls,
		OpencodeBin:    procman.DetectOpencode,
		MdbookBin:      procman.DetectMdbook,
		MdbookProjects: procman.DetectMdbookProjects,
		MdbookCreate: func(parent, name string) error {
			return procman.CreateMdbookProject(procman.DetectMdbook(), parent, name)
		},
		GitveloBin:          procman.DetectGitvelo,
		VscodeBin:           procman.DetectVSCode,
		VscodiumBin:         procman.DetectVSCodium,
		DeepseekBin:         procman.DetectDeepseek,
		BrewManaged:         autostart.BrewManaged,
		Username:            username,
		RestartDelay:        500 * time.Millisecond,
		BootID:              store.RandomID(8),
		customGateways:      map[string]*gateway.Server{},
		customGatewayWanted: map[string]int{},
		installs:            map[string]*installRun{},
		updates:             map[string]*installRun{},
		lastErrors:          map[string]string{},
		autoInstallFailed:   map[string]bool{},
		installSem:          make(chan struct{}, 1),
		RunInstall:          procman.RunInstall,
		deepseekTokens:      map[string]string{},
		deepseekLogOffsets:  map[string]int64{},
		launchTickets:       map[string]launchTicket{},
	}
}

// lang returns the configured language, falling back to en.
func (s *Service) lang() i18n.Lang {
	if l, ok := i18n.Parse(s.Config.Language); ok {
		return l
	}
	return i18n.EN
}

// Lang returns the configured UI language under the service lock (used by
// the opencode gateway for localized errors).
func (s *Service) Lang() i18n.Lang {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lang()
}

// OpencodeGatewayTarget resolves the opencode upstream for the gateway:
// the loopback address of the running opencode card plus its basic-auth
// credentials. ok is false when no opencode card is running.
func (s *Service) OpencodeGatewayTarget() (addr, user, pass string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Config.Opencode.Password == "" {
		return "", "", "", false
	}
	for _, c := range s.State.Cards {
		if c.Kind != store.KindOpencode || c.Port <= 0 {
			continue
		}
		if !s.Backend.Status(c.Kind, c.PID, c.Port).Alive {
			return "", "", "", false
		}
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)), store.OpencodeUsername, s.Config.Opencode.Password, true
	}
	return "", "", "", false
}

// MdbookGatewayTarget resolves the running mdBook server for the
// same-origin proxy: the loopback address of the running mdBook card. ok is
// false when no mdBook card is running.
func (s *Service) MdbookGatewayTarget() (addr string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.State.Cards {
		if c.Kind != store.KindMdbook || c.Port <= 0 {
			continue
		}
		if !s.Backend.Status(c.Kind, c.PID, c.Port).Alive {
			return "", false
		}
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)), true
	}
	return "", false
}

// GitveloGatewayTarget resolves the running gitvelo server for the
// same-origin reverse proxy: the loopback address of the running gitvelo
// card, but only while it runs in proxy mode (--no-auth on loopback).
// Direct-mode instances keep their own login and are never exposed through
// the gateway, so ok is false and the gateway answers the stopped page.
func (s *Service) GitveloGatewayTarget() (addr string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.State.Cards {
		if c.Kind != store.KindGitvelo || c.Port <= 0 {
			continue
		}
		if c.DisableProxy {
			return "", false
		}
		if !s.Backend.Status(c.Kind, c.PID, c.Port).Alive {
			return "", false
		}
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)), true
	}
	return "", false
}

// DeepseekGatewayTarget resolves the running DeepSeek Harness web server and
// its per-process launch token for the gateway. ok is false when the card is
// stopped or has no port.
func (s *Service) DeepseekGatewayTarget() (addr, token string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.State.Cards {
		if c.Kind != store.KindDeepseek || c.Port <= 0 {
			continue
		}
		if !s.Backend.Status(c.Kind, c.PID, c.Port).Alive {
			return "", "", false
		}
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)), s.deepseekTokenLocked(c), true
	}
	return "", "", false
}

// deepseekTokenLocked returns the cached launch token of a running card,
// parsing it from the card log on first use. The log offset recorded before
// the spawn keeps a restarted instance from reusing the previous token.
// Caller holds s.mu.
func (s *Service) deepseekTokenLocked(c store.Card) string {
	if tok := s.deepseekTokens[c.ID]; tok != "" {
		return tok
	}
	logPath := filepath.Join(s.Dir, store.LogsDir, c.ID+".log")
	tok := procman.DeepseekToken(logPath, s.deepseekLogOffsets[c.ID])
	if tok != "" {
		s.deepseekTokens[c.ID] = tok
	}
	return tok
}

// CustomGatewayTarget resolves a running custom card for its dedicated
// gateway listener. ok is false when the card is stopped, has no port, or is
// not in gateway proxy mode.
func (s *Service) CustomGatewayTarget(id string) (addr string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.State.Cards {
		c := &s.State.Cards[i]
		if c.ID != id || c.Kind != store.KindCustom || c.Custom == nil {
			continue
		}
		if c.Custom.ProxyMode != store.CustomProxyGateway || c.Port <= 0 {
			return "", false
		}
		if !s.Backend.Status(c.Kind, c.PID, c.Port).Alive {
			return "", false
		}
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)), true
	}
	return "", false
}

// CustomPathGatewayTarget resolves a running custom card for the same-origin
// /custom/<id>/ proxy.
func (s *Service) CustomPathGatewayTarget(id string) (addr string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.State.Cards {
		c := &s.State.Cards[i]
		if c.ID != id || c.Kind != store.KindCustom || c.Custom == nil {
			continue
		}
		if c.Custom.ProxyMode != store.CustomProxyPath || c.Port <= 0 {
			return "", false
		}
		if !s.Backend.Status(c.Kind, c.PID, c.Port).Alive {
			return "", false
		}
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.Port)), true
	}
	return "", false
}

// CustomGatewayPort returns the actual bound port of a custom card's
// dedicated gateway, or 0 when it is not bound.
func (s *Service) CustomGatewayPort(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.customGatewayPortLocked(id)
}

func (s *Service) customGatewayPortLocked(id string) int {
	if g := s.customGateways[id]; g != nil {
		return g.Port()
	}
	return 0
}

// proxyCapable reports whether kind supports the per-card reverse-proxy
// toggle: its "Open" URL can be either the same-origin narthex proxy or the
// app's own direct URL.
func proxyCapable(kind string) bool {
	switch kind {
	case store.KindMdbook, store.KindOpencode, store.KindGitvelo, store.KindCustom:
		return true
	}
	return false
}

// ReconcileGateway binds the opencode and gitvelo gateway listeners if they
// are not bound yet. Called at serve startup and by the card handlers. The
// listeners stay bound for the whole serve lifetime: when the app is not
// running the gateway answers a stopped page (or a login redirect), so a
// stale tab never lands on a connection-refused blank page.
func (s *Service) ReconcileGateway() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconcileGatewayLocked()
}

// Shutdown releases the gateway listeners. It is used by tests; a running
// serve exits without needing it.
func (s *Service) Shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gw.Stop()
	s.GatewayPort = 0
	s.gwWanted = 0
	s.gv.Stop()
	s.GitveloGatewayPort = 0
	s.gvWanted = 0
	s.ds.Stop()
	s.DeepseekGatewayPort = 0
	s.dsWanted = 0
	for id, g := range s.customGateways {
		g.Stop()
		delete(s.customGateways, id)
		delete(s.customGatewayWanted, id)
	}
	for _, r := range s.installs {
		if r.running && r.cancel != nil {
			r.cancel()
		}
	}
	for _, r := range s.updates {
		if r.running && r.cancel != nil {
			r.cancel()
		}
	}
}

// reconcileGatewayLocked binds each gateway if it is not bound, and rebinds
// it when the configured port changed while no instance of that app was
// using the current listener. A running card keeps the bound port until it
// is restarted, so changing the port never drops a live session.
// Caller holds s.mu.
func (s *Service) reconcileGatewayLocked() {
	s.reconcileOpencodeGatewayLocked()
	s.reconcileGitveloGatewayLocked()
	s.reconcileDeepseekGatewayLocked()
	s.reconcileCustomGatewaysLocked()
}

// reconcileCustomGatewaysLocked keeps one dedicated gateway listener bound
// for every custom card in gateway proxy mode. Listeners stay bound while the
// app is stopped so a stale tab receives the localized stopped page. Caller
// holds s.mu.
func (s *Service) reconcileCustomGatewaysLocked() {
	if s.CustomGatewayHandler == nil {
		return
	}
	want := map[string]int{}
	for i := range s.State.Cards {
		c := &s.State.Cards[i]
		if c.Kind != store.KindCustom || c.Custom == nil || c.Custom.ProxyMode != store.CustomProxyGateway {
			continue
		}
		want[c.ID] = c.Custom.GatewayPort
	}
	for id, g := range s.customGateways {
		preferred, keep := want[id]
		if !keep {
			g.Stop()
			delete(s.customGateways, id)
			delete(s.customGatewayWanted, id)
			continue
		}
		if s.customGatewayWanted[id] != preferred && g.Port() != 0 && !s.customCardRunningLocked(id) {
			g.Stop()
			delete(s.customGateways, id)
			delete(s.customGatewayWanted, id)
		}
	}
	for id, preferred := range want {
		if s.customGateways[id] != nil {
			continue
		}
		g := &gateway.Server{}
		p, err := g.Start(s.Config.Hostname, preferred, s.CustomGatewayHandler(id))
		if err != nil {
			log.Printf("custom gateway %s: %v", id, err)
			continue
		}
		s.customGateways[id] = g
		s.customGatewayWanted[id] = preferred
		if preferred > 0 && p != preferred {
			log.Printf("custom gateway %s: port %d in use, using %d instead", id, preferred, p)
		}
	}
}

func (s *Service) customCardRunningLocked(id string) bool {
	for i := range s.State.Cards {
		c := &s.State.Cards[i]
		if c.ID == id {
			return s.Backend.Status(c.Kind, c.PID, c.Port).Alive
		}
	}
	return false
}

// reconcileOpencodeGatewayLocked is the opencode half of
// reconcileGatewayLocked. Caller holds s.mu.
func (s *Service) reconcileOpencodeGatewayLocked() {
	if s.GatewayHandler == nil {
		return
	}
	want := s.Config.Opencode.GatewayPort
	if s.gw.Port() != 0 {
		if s.gwWanted == want || s.opencodeRunningLocked() {
			return
		}
		s.gw.Stop()
		s.GatewayPort = 0
	}
	p, err := s.gw.Start(s.Config.Hostname, want, s.GatewayHandler())
	if err != nil {
		log.Printf("gateway: %v", err)
		return
	}
	s.GatewayPort, s.gwWanted = p, want
	if want > 0 && p != want {
		log.Printf("gateway: port %d in use, using %d instead", want, p)
	}
}

// reconcileGitveloGatewayLocked is the gitvelo half of
// reconcileGatewayLocked. Caller holds s.mu.
func (s *Service) reconcileGitveloGatewayLocked() {
	if s.GitveloGatewayHandler == nil {
		return
	}
	want := s.Config.Gitvelo.GatewayPort
	if s.gv.Port() != 0 {
		if s.gvWanted == want || s.gitveloRunningLocked() {
			return
		}
		s.gv.Stop()
		s.GitveloGatewayPort = 0
	}
	p, err := s.gv.Start(s.Config.Hostname, want, s.GitveloGatewayHandler())
	if err != nil {
		log.Printf("gitvelo gateway: %v", err)
		return
	}
	s.GitveloGatewayPort, s.gvWanted = p, want
	if want > 0 && p != want {
		log.Printf("gitvelo gateway: port %d in use, using %d instead", want, p)
	}
}

// reconcileDeepseekGatewayLocked is the DeepSeek Harness half of
// reconcileGatewayLocked. Caller holds s.mu.
func (s *Service) reconcileDeepseekGatewayLocked() {
	if s.DeepseekGatewayHandler == nil {
		return
	}
	want := s.Config.Deepseek.GatewayPort
	if s.ds.Port() != 0 {
		if s.dsWanted == want || s.deepseekRunningLocked() {
			return
		}
		s.ds.Stop()
		s.DeepseekGatewayPort = 0
	}
	p, err := s.ds.Start(s.Config.Hostname, want, s.DeepseekGatewayHandler())
	if err != nil {
		log.Printf("deepseek gateway: %v", err)
		return
	}
	s.DeepseekGatewayPort, s.dsWanted = p, want
	if want > 0 && p != want {
		log.Printf("deepseek gateway: port %d in use, using %d instead", want, p)
	}
}

// writeError sends a localized error response. args are applied to the
// translation with fmt.Sprintf.
func (s *Service) writeError(w http.ResponseWriter, code int, key string, args ...any) {
	msg := i18n.T(s.lang(), key)
	if len(args) > 0 {
		msg = fmt.Sprintf(msg, args...)
	}
	WriteJSON(w, code, map[string]string{"error": msg})
}

// CardCapabilities tells the UI which card actions/fields are available.
// The API enforces the same policy server-side.
type CardCapabilities struct {
	EditBasic       bool `json:"editBasic"`
	EditLaunch      bool `json:"editLaunch"`
	EditProxy       bool `json:"editProxy"`
	EditGatewayPort bool `json:"editGatewayPort"`
	EditUpdate      bool `json:"editUpdate"`
	Install         bool `json:"install"`
	Delete          bool `json:"delete"`
	StartStop       bool `json:"startStop"`
}

// CardView is a Card enriched with live runtime status.
type CardView struct {
	store.Card
	Running  bool   `json:"running"`
	Healthy  bool   `json:"healthy"`
	MemoryKB int64  `json:"memoryKB"`
	Uptime   int64  `json:"uptime"`
	URL      string `json:"url"`
	// Preset is the built-in preset name (empty for custom cards).
	Preset string `json:"preset,omitempty"`
	// Launch is the effective launch configuration: editable for custom
	// cards, read-only preset details for built-in cards.
	Launch *store.LaunchConfig `json:"launch,omitempty"`
	// LockedFields lists launch fields the API refuses to change for this
	// card (built-in presets).
	LockedFields []string `json:"lockedFields,omitempty"`
	// Capabilities drives the edit/detail UI.
	Capabilities CardCapabilities `json:"capabilities"`
	// APIURL is the direct (non-gateway) base URL of a running opencode
	// server, for remote API clients such as `opencode attach` or the SDK.
	// Only set for opencode cards.
	APIURL string `json:"apiUrl,omitempty"`
	// Username and Password are the opencode web basic-auth credentials;
	// only set for opencode cards.
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	// Installing reports an in-flight install command for a custom card.
	Installing bool `json:"installing,omitempty"`
	// InstallError is the localized/raw error of the last failed install.
	InstallError string `json:"installError,omitempty"`
	// Updating reports an in-flight update command on any card.
	Updating bool `json:"updating,omitempty"`
	// UpdateError is the localized/raw error of the last failed update.
	UpdateError string `json:"updateError,omitempty"`
	// LastError is the last start/install error; it survives a poll so the
	// UI can explain why a card did not start.
	LastError string `json:"lastError,omitempty"`
}

func (s *Service) view(c store.Card, reqHost string) CardView {
	v := CardView{Card: c}
	v.Preset = c.Kind
	if c.Kind == store.KindCustom {
		v.Preset = ""
	}
	v.Launch = s.launchFor(c)
	v.LockedFields = lockedLaunchFields(c.Kind)
	v.Capabilities = capabilitiesFor(c.Kind)
	switch c.Kind {
	case store.KindOpencode:
		v.Username = store.OpencodeUsername
		v.Password = s.Config.Opencode.Password
	case store.KindVSCode:
		// The web UI asks for the connection token only (no username).
		v.Password = s.Config.Vscode.ConnectionToken
	case store.KindVSCodium:
		// The web UI asks for the connection token only (no username).
		v.Password = s.Config.Vscodium.ConnectionToken
	}
	if r := s.installs[c.ID]; r != nil {
		v.Installing = r.running
		v.InstallError = r.errText
	}
	if r := s.updates[c.ID]; r != nil {
		v.Updating = r.running
		v.UpdateError = r.errText
	}
	v.LastError = s.lastErrors[c.ID]
	st := s.Backend.Status(c.Kind, c.PID, c.Port)
	v.Running = st.Alive
	if st.Alive {
		v.Healthy = st.Healthy
		v.MemoryKB = st.MemoryKB
		if c.StartedAt > 0 {
			v.Uptime = time.Now().Unix() - c.StartedAt
		}
		// Servers bind 0.0.0.0 (LAN access) when configured so: the link
		// is built from the visitor's request host so it works from other
		// devices. An explicitly configured internal network address wins
		// over the request host.
		proxy := proxyCapable(c.Kind) && !c.DisableProxy
		if c.Kind == store.KindCustom && c.Custom != nil {
			proxy = c.Custom.ProxyMode != store.CustomProxyOff
		}
		v.URL = s.instanceURL(reqHost, c, proxy)
		if c.Kind == store.KindOpencode {
			v.APIURL = s.directURL(reqHost, c.Kind, c.Port)
		}
	}
	return v
}

// launchFor returns the effective launch configuration of a card. Custom
// cards use their stored configuration; built-in cards expose a read-only
// preset generated from their kind and current config.
func (s *Service) launchFor(c store.Card) *store.LaunchConfig {
	if c.Kind == store.KindCustom {
		if c.Custom == nil {
			return &store.LaunchConfig{}
		}
		cp := *c.Custom
		store.NormalizeCustomCard(&cp)
		return &cp
	}
	l := &store.LaunchConfig{
		ExecMode:  store.CustomExecArgs,
		PortMode:  store.CustomPortAuto,
		ProxyMode: s.presetProxyMode(c),
	}
	switch c.Kind {
	case store.KindComfyUI:
		l.Exec = "python (ComfyUI Desktop install, auto-detected)"
		l.Command = "main.py --port {port} --listen {host}"
	case store.KindOpencode:
		l.Exec = "opencode"
		l.Command = "serve --port {port} --hostname {host}"
	case store.KindMdbook:
		l.Exec = "mdbook"
		l.Command = "serve --port {port} --hostname {host}"
		l.WorkDir = c.Dir
	case store.KindGitvelo:
		l.Exec = "gitvelo"
		l.Command = "serve [--no-auth] --host {host} --port {port}"
	case store.KindVSCode:
		l.Exec = "code"
		l.Command = "serve-web --host {host} --port {port} --connection-token …"
	case store.KindVSCodium:
		l.Exec = "codium"
		l.Command = "serve-web --host {host} --port {port} --connection-token …"
	case store.KindDeepseek:
		l.Exec = "dsh"
		l.Command = "web --host 127.0.0.1 --port {port} --no-open"
	}
	switch c.Kind {
	case store.KindOpencode:
		l.GatewayPort = s.Config.Opencode.GatewayPort
	case store.KindGitvelo:
		l.GatewayPort = s.Config.Gitvelo.GatewayPort
	case store.KindDeepseek:
		l.GatewayPort = s.Config.Deepseek.GatewayPort
	}
	return l
}

// presetProxyMode maps the legacy DisableProxy toggle to a proxy mode for
// the read-only preset view.
func (s *Service) presetProxyMode(c store.Card) string {
	if c.Kind == store.KindDeepseek {
		// dsh binds loopback only, so the preset always shows the gateway.
		return store.CustomProxyGateway
	}
	if !proxyCapable(c.Kind) {
		return store.CustomProxyOff
	}
	if c.DisableProxy {
		return store.CustomProxyOff
	}
	switch c.Kind {
	case store.KindMdbook:
		return store.CustomProxyPath
	case store.KindOpencode, store.KindGitvelo:
		return store.CustomProxyGateway
	}
	return store.CustomProxyOff
}

// lockedLaunchFields lists the launch fields a built-in preset refuses to
// change. Custom cards return nil (all fields editable).
func lockedLaunchFields(kind string) []string {
	if kind == store.KindCustom {
		return nil
	}
	return []string{"execMode", "exec", "command", "workDir", "portMode", "port", "installEnabled", "installAuto", "installCommand"}
}

// capabilitiesFor describes the operations available for a kind.
func capabilitiesFor(kind string) CardCapabilities {
	if kind == store.KindCustom {
		return CardCapabilities{
			EditBasic:       true,
			EditLaunch:      true,
			EditProxy:       true,
			EditGatewayPort: true,
			EditUpdate:      true,
			Install:         true,
			Delete:          true,
			StartStop:       true,
		}
	}
	return CardCapabilities{
		EditBasic:       true,
		EditLaunch:      false,
		EditProxy:       proxyCapable(kind),
		EditGatewayPort: kind == store.KindOpencode || kind == store.KindGitvelo || kind == store.KindDeepseek,
		EditUpdate:      true,
		Install:         false,
		Delete:          true,
		StartStop:       true,
	}
}

// instanceURL builds the base URL for a running card. When an internal
// network address is configured it is used as-is (it may carry its own
// port); otherwise the host mirrors how the visitor reached narthex (LAN
// access) or falls back to loopback. The proxy-capable kinds (mdbook,
// opencode, gitvelo) return the proxy URL when proxy is on and
// their direct port URL otherwise; the VS Code-family kinds append their
// connection token (`?tkn=`) because the server answers 403 without it.
func (s *Service) instanceURL(reqHost string, card store.Card, proxy bool) string {
	kind, port := card.Kind, card.Port
	if kind == store.KindMdbook && proxy {
		// mdBook is proxied same-origin under the dashboard listener, so
		// the book is reachable through the same reverse proxy / tunnel as
		// narthex with no extra port to expose. The root-relative URL
		// keeps working behind any host or scheme.
		return gateway.MdbookPrefix + "/"
	}
	if kind == store.KindCustom {
		if port <= 0 || card.Custom == nil {
			return ""
		}
		switch card.Custom.ProxyMode {
		case store.CustomProxyPath:
			return gateway.CustomPrefix + "/" + card.ID + "/"
		case store.CustomProxyGateway:
			gp := s.customGatewayPortLocked(card.ID)
			if gp == 0 {
				return ""
			}
			return s.baseURLForHost(reqHost, s.hostForListen(s.Config.Hostname, reqHost), gp)
		default:
			return s.baseURL(reqHost, kind, port)
		}
	}
	if kind == store.KindOpencode && proxy && s.GatewayPort > 0 {
		port = s.GatewayPort
	}
	if kind == store.KindGitvelo && proxy {
		// The gitvelo gateway binds the dashboard listen address, not
		// Gitvelo.Hostname (which only shapes the direct-mode server), so
		// the "Open" URL follows the dashboard's reachability. Without a
		// bound gateway there is no reachable URL: proxy mode binds the
		// child to loopback, so its direct port is not a fallback.
		if s.GitveloGatewayPort == 0 {
			return ""
		}
		return s.baseURLForHost(reqHost, s.hostForListen(s.Config.Hostname, reqHost), s.GitveloGatewayPort)
	}
	if kind == store.KindDeepseek {
		// dsh only accepts a concrete interface literal, so the child is
		// loopback-bound and always fronted by the dedicated gateway.
		if s.DeepseekGatewayPort == 0 {
			return ""
		}
		return s.baseURLForHost(reqHost, s.hostForListen(s.Config.Hostname, reqHost), s.DeepseekGatewayPort)
	}
	base := s.baseURL(reqHost, kind, port)
	if token := s.codeToken(kind); token != "" {
		u, err := url.Parse(base)
		if err != nil {
			return base
		}
		q := u.Query()
		q.Set("tkn", token)
		u.RawQuery = q.Encode()
		return u.String()
	}
	return base
}

// directURL builds the base URL that bypasses the gateway (the app's own
// listen port), used for the direct opencode API endpoint.
func (s *Service) directURL(reqHost, kind string, port int) string {
	return s.baseURL(reqHost, kind, port)
}

// baseURL assembles a card base URL from the internal address (when set)
// or the request host, following the app's listen address rules.
func (s *Service) baseURL(reqHost, kind string, port int) string {
	return s.baseURLForHost(reqHost, s.instanceHost(reqHost, kind), port)
}

// baseURLForHost is baseURL with an already resolved visitor-facing host.
func (s *Service) baseURLForHost(reqHost, host string, port int) string {
	if addr := strings.TrimSpace(s.Config.InternalAddress); addr != "" {
		addr = strings.TrimPrefix(addr, "http://")
		addr = strings.TrimPrefix(addr, "https://")
		addr = strings.TrimSuffix(addr, "/")
		if h, _, err := net.SplitHostPort(addr); err == nil {
			// Only the host is taken from the internal address: the port
			// belongs to the caller (the card's own port or its gateway), and
			// keeping the typed one sent every card to the dashboard's port.
			addr = h
		}
		return fmt.Sprintf("http://%s:%d/", strings.Trim(addr, "[]"), port)
	}
	return fmt.Sprintf("http://%s:%d/", host, port)
}

// codeToken returns the connection token of the VS Code-family kinds. It
// is embedded in the "Open" URL so the browser sets the auth cookie on
// first load (the server redirects to / and answers 200 afterwards).
func (s *Service) codeToken(kind string) string {
	switch kind {
	case store.KindVSCode:
		return s.Config.Vscode.ConnectionToken
	case store.KindVSCodium:
		return s.Config.Vscodium.ConnectionToken
	}
	return ""
}

// instanceHost picks the host used in card "open" URLs: when a server
// kind binds a non-loopback address (LAN access), links are built from
// the visitor's request host; loopback-only kinds use 127.0.0.1.
func (s *Service) instanceHost(reqHost string, kind string) string {
	return s.hostForListen(s.listenHost(kind), reqHost)
}

// listenHost returns the configured listen address of a kind's server.
func (s *Service) listenHost(kind string) string {
	host := s.Config.ComfyUI.Hostname
	switch kind {
	case store.KindOpencode:
		host = s.Config.Opencode.Hostname
	case store.KindMdbook:
		host = s.Config.Mdbook.Hostname
	case store.KindGitvelo:
		host = s.Config.Gitvelo.Hostname
	case store.KindVSCode:
		host = s.Config.Vscode.Hostname
	case store.KindVSCodium:
		host = s.Config.Vscodium.Hostname
	case store.KindCustom:
		host = s.Config.Custom.Hostname
	}
	return host
}

// hostForListen resolves the visitor-facing host for a listener bound to
// listenHost: a non-loopback bind mirrors the request host (LAN access),
// a loopback bind uses 127.0.0.1.
func (s *Service) hostForListen(listenHost, reqHost string) string {
	if !IsLoopback(listenHost) && reqHost != "" {
		if hostname, _, err := net.SplitHostPort(reqHost); err == nil {
			return strings.Trim(hostname, "[]")
		}
		return strings.Trim(reqHost, "[]")
	}
	return "127.0.0.1"
}

// IsLoopback reports whether host is a loopback address.
func IsLoopback(host string) bool {
	h := host
	if hostname, _, err := net.SplitHostPort(host); err == nil {
		h = hostname
	}
	h = strings.Trim(h, "[]")
	return h == "127.0.0.1" || h == "localhost" || h == "::1" || h == ""
}

// HandleLogin verifies username and password and issues a signed session
// cookie. Failures are deliberately reported with the same error to avoid
// account enumeration.
func (s *Service) HandleLogin(w http.ResponseWriter, r *http.Request) {
	ip := r.RemoteAddr
	if host := r.Header.Get("X-Forwarded-For"); host != "" {
		ip = host
	}
	if !s.Limiter.Allow(ip) {
		s.writeError(w, http.StatusTooManyRequests, "err.tooManyAttempts")
		return
	}
	if s.Config.PasswordHash == "" {
		s.writeError(w, http.StatusInternalServerError, "err.noPasswordConfigured")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "err.invalidRequest")
		return
	}
	userOK := subtle.ConstantTimeCompare([]byte(s.Username), []byte(req.Username)) == 1
	if !userOK || !auth.VerifyPassword(s.Config.PasswordHash, req.Password) {
		s.writeError(w, http.StatusUnauthorized, "err.credentialsWrong")
		return
	}
	// A correct login resets the quota so that success never counts
	// against the rate limiter.
	s.Limiter.Reset(ip)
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
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// HandleAccount changes the username and/or password. The current password
// must be provided. Any change rotates the session secret (all other
// sessions die) and re-encrypts the username with the new secret; a fresh
// session cookie is issued for the current request so the caller stays
// logged in.
func (s *Service) HandleAccount(w http.ResponseWriter, r *http.Request) {
	ip := r.RemoteAddr
	if host := r.Header.Get("X-Forwarded-For"); host != "" {
		ip = host
	}
	if !s.Limiter.Allow(ip) {
		s.writeError(w, http.StatusTooManyRequests, "err.tooManyAttempts")
		return
	}
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		Username        string `json:"username"`
		NewPassword     string `json:"newPassword"`
	}
	if err := readJSON(r, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "err.invalidRequest")
		return
	}
	if !auth.VerifyPassword(s.Config.PasswordHash, req.CurrentPassword) {
		s.writeError(w, http.StatusUnauthorized, "err.credentialsWrong")
		return
	}
	username := s.Username
	if req.Username != "" {
		if len(req.Username) > 32 {
			s.writeError(w, http.StatusBadRequest, "err.usernameInvalid")
			return
		}
		username = req.Username
	}
	if req.NewPassword != "" && len(req.NewPassword) < 6 {
		s.writeError(w, http.StatusBadRequest, "err.passwordTooShort")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.Config.SessionSecret = store.RandomID(32)
	enc, err := secretbox.Encrypt(s.Config.SessionSecret, username)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "err.saveFailed", err.Error())
		return
	}
	s.Config.UsernameEnc = enc
	if req.NewPassword != "" {
		hash, err := auth.HashPassword(req.NewPassword)
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, "err.hashPassword", err)
			return
		}
		s.Config.PasswordHash = hash
	}
	if err := store.SaveConfig(filepath.Join(s.Dir, store.ConfigFile), s.Config); err != nil {
		s.writeError(w, http.StatusInternalServerError, "err.saveFailed", err.Error())
		return
	}
	s.Username = username
	s.Limiter.Reset(ip)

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
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "username": username})
}

func (s *Service) sessionTTL() time.Duration {
	hours := s.Config.SessionTTLHours
	if hours <= 0 {
		hours = 720
	}
	return time.Duration(hours) * time.Hour
}

// HandleLogout clears the session cookie.
func (s *Service) HandleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// HandleSession reports whether the request carries a valid session, and
// which UI language the config uses (so the login page can render the
// right language before authentication).
func (s *Service) HandleSession(w http.ResponseWriter, r *http.Request) {
	_, ok := sessionID(s.Config.SessionSecret, r)
	WriteJSON(w, http.StatusOK, map[string]any{
		"authed":            ok,
		"lang":              s.Config.Language,
		"bootId":            s.BootID,
		"pageBackground":    s.Config.PageBackground,
		"pageBackgroundUrl": s.pageBackgroundURL(),
	})
}

// pageBackgroundURL resolves the configured page background to a servable
// URL (preset asset or upload). Returning a URL lets the login page share
// the dashboard background before the visitor is authenticated.
func (s *Service) pageBackgroundURL() string {
	id := s.Config.PageBackground
	for _, b := range s.backgrounds() {
		if b.ID == id {
			return b.URL
		}
	}
	return ""
}

// HandleRestart restarts the narthex process so a freshly built binary
// takes effect. It answers 501 when no restart action is wired up. The
// restart itself is deferred until after the response is flushed, so the
// client always receives the 200 (and can then poll /api/session for the
// new bootId).
func (s *Service) HandleRestart(w http.ResponseWriter, r *http.Request) {
	if s.Restart == nil {
		s.writeError(w, http.StatusNotImplemented, "err.restartUnsupported")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	delay := s.RestartDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	time.AfterFunc(delay, s.Restart)
}

func sessionID(secret string, r *http.Request) (string, bool) {
	c, err := r.Cookie(auth.SessionCookieName)
	if err != nil {
		return "", false
	}
	return auth.Verify(secret, c.Value)
}

// HandleSettings updates runtime settings: language, pageBackground,
// slogan, internalAddress. Fields left zero (or nil pointers) are
// untouched.
func (s *Service) HandleSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Language        string  `json:"language"`
		PageBackground  string  `json:"pageBackground"`
		Slogan          *string `json:"slogan"`
		InternalAddress *string `json:"internalAddress"`
		GatewayPort     *int    `json:"gatewayPort"`
		// GitveloGatewayPort is the fixed gateway port for the gitvelo card.
		GitveloGatewayPort *int `json:"gitveloGatewayPort"`
		// DeepseekGatewayPort is the fixed gateway port for the DeepSeek
		// Harness card.
		DeepseekGatewayPort *int `json:"deepseekGatewayPort"`
	}
	if err := readJSON(r, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "err.invalidRequest")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	gatewayChanged := false
	if req.Language != "" {
		lang, ok := i18n.Parse(req.Language)
		if !ok {
			s.writeError(w, http.StatusBadRequest, "err.invalidLang", req.Language)
			return
		}
		s.Config.Language = string(lang)
	}
	if req.PageBackground != "" {
		if !s.backgroundAllowed(req.PageBackground) {
			s.writeError(w, http.StatusBadRequest, "err.invalidBackground")
			return
		}
		s.Config.PageBackground = req.PageBackground
	}
	if req.Slogan != nil {
		if len(*req.Slogan) > 80 {
			s.writeError(w, http.StatusBadRequest, "err.sloganTooLong")
			return
		}
		s.Config.Slogan = req.Slogan
	}
	if req.InternalAddress != nil {
		addr := strings.TrimSpace(*req.InternalAddress)
		if len(addr) > 253 {
			s.writeError(w, http.StatusBadRequest, "err.addressTooLong")
			return
		}
		s.Config.InternalAddress = addr
	}
	if req.GatewayPort != nil {
		p := *req.GatewayPort
		if p < 1 || p > 65535 || p == s.Config.Port {
			s.writeError(w, http.StatusBadRequest, "err.invalidGatewayPort")
			return
		}
		if p != s.Config.Opencode.GatewayPort {
			// Saved immediately. A running opencode card keeps the bound
			// port (see reconcileGatewayLocked); the new port applies once
			// the card is restarted.
			s.Config.Opencode.GatewayPort = p
			gatewayChanged = true
		}
	}
	if req.GitveloGatewayPort != nil {
		p := *req.GitveloGatewayPort
		if p < 1 || p > 65535 || p == s.Config.Port {
			s.writeError(w, http.StatusBadRequest, "err.invalidGatewayPort")
			return
		}
		if p != s.Config.Gitvelo.GatewayPort {
			// Same semantics as the opencode gateway port: a running
			// gitvelo card keeps the bound port until it is restarted.
			s.Config.Gitvelo.GatewayPort = p
			gatewayChanged = true
		}
	}
	if req.DeepseekGatewayPort != nil {
		p := *req.DeepseekGatewayPort
		if p < 1 || p > 65535 || p == s.Config.Port {
			s.writeError(w, http.StatusBadRequest, "err.invalidGatewayPort")
			return
		}
		if p != s.Config.Deepseek.GatewayPort {
			s.Config.Deepseek.GatewayPort = p
			gatewayChanged = true
		}
	}
	if err := store.SaveConfig(filepath.Join(s.Dir, store.ConfigFile), s.Config); err != nil {
		s.writeError(w, http.StatusInternalServerError, "err.saveFailed", err.Error())
		return
	}
	if gatewayChanged {
		s.reconcileGatewayLocked()
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"language":            s.Config.Language,
		"pageBackground":      s.Config.PageBackground,
		"slogan":              s.sloganValue(),
		"internalAddress":     s.Config.InternalAddress,
		"gatewayPort":         s.Config.Opencode.GatewayPort,
		"gitveloGatewayPort":  s.Config.Gitvelo.GatewayPort,
		"deepseekGatewayPort": s.Config.Deepseek.GatewayPort,
	})
}

func (s *Service) sloganValue() string {
	if s.Config.Slogan != nil {
		return *s.Config.Slogan
	}
	return i18n.T(s.lang(), "slogan.default")
}

// appInfo describes a detectable desktop app. Reason is an i18n key
// explaining why the app cannot be added ("" when it is installed and
// usable); the UI shows it for disabled entries in the add-card dialog.
type appInfo struct {
	Installed bool   `json:"installed"`
	Label     string `json:"label"`
	Reason    string `json:"reason,omitempty"`
}

// appInfoFor assembles the meta entry for kind.
func (s *Service) appInfoFor(kind string) appInfo {
	return appInfo{
		Installed: s.appInstalled(kind),
		Label:     kindLabel(kind),
		Reason:    s.appUnavailableReason(kind),
	}
}

// appUnavailableReason returns an i18n key explaining why the app for kind
// cannot be added, or "" when it is installed and usable.
func (s *Service) appUnavailableReason(kind string) string {
	switch kind {
	case store.KindComfyUI:
		if s.ComfyUIAppDir() == "" {
			return "add.reason.notInstalled"
		}
		if len(s.ComfyUIDirs()) == 0 {
			return "add.reason.comfyNoInstall"
		}
	case store.KindOpencode:
		if s.OpencodeBin() == "" {
			return "add.reason.notInstalled"
		}
	case store.KindMdbook:
		if s.MdbookBin() == "" {
			return "add.reason.notInstalled"
		}
		if len(s.Config.Mdbook.Dirs) == 0 {
			return "add.reason.mdbookNoDirs"
		}
	case store.KindVSCode:
		if s.VscodeBin() == "" {
			return "add.reason.notInstalled"
		}
	case store.KindGitvelo:
		if s.GitveloBin() == "" {
			return "add.reason.notInstalled"
		}
	case store.KindVSCodium:
		if s.VscodiumBin() == "" {
			return "add.reason.notInstalled"
		}
	case store.KindDeepseek:
		if s.DeepseekBin() == "" {
			return "add.reason.notInstalled"
		}
	}
	return ""
}

// HandleMeta lists the icon presets, the selectable backgrounds (presets
// and uploads), the detected desktop apps and current settings, so the UI
// can render pickers. Apps that are not installed are still reported so
// the UI knows they must be hidden.
func (s *Service) HandleMeta(w http.ResponseWriter, r *http.Request) {
	apps := map[string]appInfo{
		store.KindComfyUI:  s.appInfoFor(store.KindComfyUI),
		store.KindOpencode: s.appInfoFor(store.KindOpencode),
		store.KindMdbook:   s.appInfoFor(store.KindMdbook),
		store.KindGitvelo:  s.appInfoFor(store.KindGitvelo),
		store.KindVSCode:   s.appInfoFor(store.KindVSCode),
		store.KindVSCodium: s.appInfoFor(store.KindVSCodium),
		store.KindDeepseek: s.appInfoFor(store.KindDeepseek),
		store.KindCustom:   s.appInfoFor(store.KindCustom),
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"icons":               assetNames("assets/icons", ".svg"),
		"backgrounds":         s.backgrounds(),
		"apps":                apps,
		"lang":                s.Config.Language,
		"pageBackground":      s.Config.PageBackground,
		"slogan":              s.sloganValue(),
		"username":            s.Username,
		"internalAddress":     s.Config.InternalAddress,
		"lanUrls":             s.lanURLs(),
		"gatewayPort":         s.Config.Opencode.GatewayPort,
		"gitveloGatewayPort":  s.Config.Gitvelo.GatewayPort,
		"deepseekGatewayPort": s.Config.Deepseek.GatewayPort,
	})
}

// lanURLs lists the dashboard base URLs on this machine's LAN interfaces.
// Empty in local-only mode (hostname 127.0.0.1). Other devices — including
// a reverse proxy or tunnel — should point at one of these, unlike the
// 0.0.0.0 listen address, which is not visitable.
func (s *Service) lanURLs() []string {
	if IsLoopback(s.Config.Hostname) {
		return []string{}
	}
	urls := make([]string, 0, 2)
	for _, ip := range netutil.LANIPv4s() {
		urls = append(urls, fmt.Sprintf("http://%s/", net.JoinHostPort(ip, strconv.Itoa(s.Config.Port))))
	}
	return urls
}

func assetNames(dir, ext string) []string {
	entries, err := fs.ReadDir(web.Files, dir)
	if err != nil {
		return []string{}
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ext) {
			names = append(names, strings.TrimSuffix(e.Name(), ext))
		}
	}
	return names
}
