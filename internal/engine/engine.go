// Package engine wires the narthex HTTP server and its process backend.
// It is shared by the `serve` CLI subcommand and by the desktop client's
// embedded local service, so both run exactly the same code path.
package engine

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"narthex/internal/account"
	"narthex/internal/api"
	"narthex/internal/auth"
	"narthex/internal/i18n"
	"narthex/internal/procman"
	"narthex/internal/server"
	"narthex/internal/store"
)

// ErrAlreadyRunning reports that a narthex server is already answering on
// the configured address. The client uses the existing URL to offer the
// running server instead of starting a second manager for the same state.
var ErrAlreadyRunning = errors.New("narthex is already running")

// AlreadyRunningError carries the URL of the server that was found.
type AlreadyRunningError struct {
	URL string
}

func (e *AlreadyRunningError) Error() string { return ErrAlreadyRunning.Error() }

// Is lets callers use errors.Is(err, ErrAlreadyRunning).
func (e *AlreadyRunningError) Is(target error) bool { return target == ErrAlreadyRunning }

// Options configures Start.
type Options struct {
	// ConfigPath is the server config file. Empty uses the default.
	ConfigPath string
	// Port overrides the configured listen port and is persisted when
	// positive (the CLI --port flag).
	Port int
	// Hostname overrides the configured listen address and is persisted
	// when non-empty (the CLI --hostname flag).
	Hostname string
	// Lang overrides the UI/CLI language for this run and is persisted.
	Lang string
	// BindHostname overrides only the actual bind address without touching
	// the config. The client uses 127.0.0.1 for its embedded service.
	BindHostname string
	// Ephemeral binds a kernel-assigned port instead of the configured one
	// (used by tests and by callers that do not want to touch the
	// configured port).
	Ephemeral bool
	// DisableAutostart hides the launchd auto-start toggle (the client's
	// embedded service cannot install a CLI job for the GUI executable).
	DisableAutostart bool
	// Restart is invoked by POST /api/restart. nil disables the endpoint.
	Restart func()
}

// Info reports one-time startup facts for the CLI to print.
type Info struct {
	FirstRun                  bool
	GeneratedPassword         string
	GeneratedOpencodePassword string
	GeneratedVscodeToken      string
	GeneratedVscodiumToken    string
	DetectedApps              []string
}

// Engine is a running narthex server with its backend and HTTP listener.
type Engine struct {
	ConfigPath string
	Config     *store.Config
	Service    *api.Service
	Server     *server.Server
	Listener   net.Listener
	// Address is the configured bind address (host:port), suitable for the
	// "listening" message. URL is the browser-usable loopback URL.
	Address string
	URL     string
	Info    Info
}

// Start loads the config (creating one on first run), starts the process
// backend and binds the HTTP listener.
func Start(opts Options) (*Engine, error) {
	configPath := opts.ConfigPath
	if configPath == "" {
		configPath = filepath.Join(store.Dir(), store.ConfigFile)
	}

	cfg, err := store.LoadConfig(configPath)
	firstRun := errors.Is(err, os.ErrNotExist)
	if err != nil && !firstRun {
		return nil, fmt.Errorf(i18n.T(i18n.EN, "err.loadConfig"), configPath, err)
	}
	if firstRun {
		cfg = store.DefaultConfig()
	}

	lang, err := resolveLang(opts.Lang, cfg)
	if err != nil {
		return nil, err
	}
	if opts.Lang != "" {
		cfg.Language = opts.Lang
	}
	if opts.Port > 0 {
		cfg.Port = opts.Port
	}
	if opts.Hostname != "" {
		cfg.Hostname = opts.Hostname
	}
	L := func(key string, args ...any) string {
		msg := i18n.T(lang, key)
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}

	// Probe the configured address before touching the config: when a
	// server is already running, its in-memory session secret must stay
	// authoritative and the client's local mode must not rewrite it.
	addr := net.JoinHostPort(cfg.Hostname, strconv.Itoa(cfg.Port))
	if existing, running, busy := probe(addr); running {
		return nil, &AlreadyRunningError{URL: existing}
	} else if busy {
		return nil, fmt.Errorf("%s", L("err.portBusy", addr))
	}

	info := Info{FirstRun: firstRun}
	changed := firstRun
	if firstRun {
		generated := auth.GeneratePassword(16)
		hash, err := auth.HashPassword(generated)
		if err != nil {
			return nil, fmt.Errorf(L("err.hashPassword"), err)
		}
		cfg.PasswordHash = hash
		if err := account.RotateSecret(cfg, store.DefaultUsername); err != nil {
			return nil, fmt.Errorf("%s", L("err.usernameInvalid"))
		}
		info.GeneratedPassword = generated
	}
	if cfg.SessionSecret == "" {
		cfg.SessionSecret = store.RandomID(32)
		changed = true
	}
	if cfg.Opencode.Password == "" {
		// The opencode web server binds 0.0.0.0 (LAN access), so it must
		// be behind basic auth; a random password is generated once and
		// persisted. It is shown on the opencode card and printed here.
		cfg.Opencode.Password = auth.GeneratePassword(16)
		changed = true
		info.GeneratedOpencodePassword = cfg.Opencode.Password
	}
	if cfg.Vscode.ConnectionToken == "" {
		// The VS Code web server binds 0.0.0.0 (LAN access), so it must
		// be behind a connection token; a random token is generated once
		// and persisted.
		cfg.Vscode.ConnectionToken = auth.GeneratePassword(16)
		changed = true
		info.GeneratedVscodeToken = cfg.Vscode.ConnectionToken
	}
	if cfg.Vscodium.ConnectionToken == "" {
		// The VSCodium web server binds 0.0.0.0 (LAN access), so it must
		// be behind a connection token; a random token is generated once
		// and persisted.
		cfg.Vscodium.ConnectionToken = auth.GeneratePassword(16)
		changed = true
		info.GeneratedVscodiumToken = cfg.Vscodium.ConnectionToken
	}
	username, err := account.ResolveUsername(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.UsernameEnc == "" {
		// Migration for configs created before accounts existed: keep the
		// existing session secret so live sessions stay valid.
		if err := account.EncryptUsername(cfg, username); err == nil {
			changed = true
		} else {
			return nil, fmt.Errorf("%s", L("err.usernameInvalid"))
		}
	}
	if cfg.PasswordHash == "" {
		return nil, fmt.Errorf("%s", L("err.noPassword"))
	}
	dir := filepath.Dir(configPath)
	if err := store.EnsureDir(dir); err != nil {
		return nil, err
	}
	if changed {
		if err := store.SaveConfig(configPath, cfg); err != nil {
			return nil, fmt.Errorf("%v: %w", L("err.saveConfig"), err)
		}
	}

	bindHost := cfg.Hostname
	if opts.BindHostname != "" {
		// Apply a bind-only override to the in-memory config without
		// changing the persisted server settings.
		bindHost = opts.BindHostname
		cfg.Hostname = opts.BindHostname
	}
	bindPort := cfg.Port
	if opts.Ephemeral {
		bindPort = 0
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(bindHost, strconv.Itoa(bindPort)))
	if err != nil {
		return nil, fmt.Errorf("%s", L("err.portBusy", addr))
	}

	backend := procman.New(cfg.ComfyUI.Hostname, cfg.ComfyUI.PortRange, filepath.Join(dir, store.LogsDir))
	backend.OpencodeHostname = cfg.Opencode.Hostname
	backend.OpencodePortRange = cfg.Opencode.PortRange
	backend.OpencodePassword = cfg.Opencode.Password
	backend.MdbookHostname = cfg.Mdbook.Hostname
	backend.MdbookPortRange = cfg.Mdbook.PortRange
	backend.GitveloHostname = cfg.Gitvelo.Hostname
	backend.GitveloPortRange = cfg.Gitvelo.PortRange
	backend.VscodeHostname = cfg.Vscode.Hostname
	backend.VscodePortRange = cfg.Vscode.PortRange
	backend.VscodeConnectionToken = cfg.Vscode.ConnectionToken
	backend.VscodiumHostname = cfg.Vscodium.Hostname
	backend.VscodiumPortRange = cfg.Vscodium.PortRange
	backend.VscodiumConnectionToken = cfg.Vscodium.ConnectionToken
	backend.VscodeDataDir = DataDirFor(dir, cfg.Vscode.DataDir, "vscode-data")
	backend.VscodiumDataDir = DataDirFor(dir, cfg.Vscodium.DataDir, "vscodium-data")
	backend.VscodeMachineSettingsFile = ResolveFromDir(dir, cfg.Vscode.MachineSettingsFile)
	backend.VscodiumMachineSettingsFile = ResolveFromDir(dir, cfg.Vscodium.MachineSettingsFile)
	backend.DeepseekHostname = cfg.Deepseek.Hostname
	backend.SetInternalAddress(cfg.InternalAddress)
	backend.DeepseekProxied = cfg.Deepseek.Proxy
	backend.DeepseekPortRange = cfg.Deepseek.PortRange
	backend.CustomHostname = cfg.Custom.Hostname
	backend.CustomPortRange = cfg.Custom.PortRange
	backend.CustomPathDirs = cfg.Custom.PathDirs

	state, err := store.LoadState(filepath.Join(dir, store.StateFile))
	if err != nil {
		ln.Close()
		return nil, fmt.Errorf(L("err.loadState"), err)
	}

	svc := api.NewService(dir, cfg, state, backend, username)
	svc.Restart = opts.Restart
	svc.AutostartDisabled = opts.DisableAutostart
	if err := svc.StartDeepseekGateway(); err != nil {
		// The gateway is optional: keep serving and let the card fall back to
		// its direct URL instead of refusing to start.
		fmt.Fprintf(os.Stderr, "narthex: DeepSeek Harness gateway: %v\n", err)
	}
	srv := server.New(cfg, svc)

	info.DetectedApps = DetectedApps(cfg)
	e := &Engine{
		ConfigPath: configPath,
		Config:     cfg,
		Service:    svc,
		Server:     srv,
		Listener:   ln,
		Address:    addr,
		Info:       info,
	}
	e.URL = "http://" + displayAddr(ln.Addr().String())
	return e, nil
}

// Serve serves the bound listener until it is closed.
func (e *Engine) Serve() error {
	if e.Listener == nil {
		return errors.New("engine is not started")
	}
	if err := http.Serve(e.Listener, e.Server.Handler()); err != nil &&
		!errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}

// Shutdown releases install/update runs and closes the HTTP listener.
func (e *Engine) Shutdown() {
	if e.Service != nil {
		e.Service.Shutdown()
	}
	if e.Listener != nil {
		_ = e.Listener.Close()
	}
}

// SessionToken mints a signed session for the embedded client, which owns
// the engine and therefore does not need the dashboard password.
func (e *Engine) SessionToken(ttl time.Duration) string {
	return auth.Sign(e.Config.SessionSecret, "client-"+store.RandomID(8), time.Now().Add(ttl).Unix())
}

// probe reports whether a narthex server answers on addr and whether the
// port is occupied by something else.
func probe(addr string) (url string, running, busy bool) {
	conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return "", false, false
	}
	conn.Close()
	base := "http://" + displayAddr(addr)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(base + "/api/session")
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return base, true, false
		}
	}
	return base, false, true
}

// DetectedApps returns the labels of the installed apps narthex manages.
func DetectedApps(cfg *store.Config) []string {
	var labels []string
	if procman.DetectComfyUIApp() != "" && len(procman.DetectComfyUIInstalls()) > 0 {
		labels = append(labels, "ComfyUI")
	}
	if procman.DetectOpencode() != "" {
		labels = append(labels, "OpenCode")
	}
	if procman.DetectMdbook() != "" && len(cfg.Mdbook.Dirs) > 0 {
		labels = append(labels, "MdBook")
	}
	if procman.DetectGitvelo() != "" {
		labels = append(labels, "GitVelo")
	}
	if procman.DetectVSCode() != "" {
		labels = append(labels, "VS Code")
	}
	if procman.DetectVSCodium() != "" {
		labels = append(labels, "VSCodium")
	}
	if procman.DetectDeepseek() != "" {
		labels = append(labels, "DeepSeek Harness")
	}
	return labels
}

// ResolveFromDir resolves a configured path against dir: an empty path is
// returned unchanged, a leading ~/ (or bare ~) is expanded to the user's
// home, an absolute path is returned as-is, and a relative path is joined
// with dir.
func ResolveFromDir(dir, path string) string {
	return store.ExpandPath(dir, path)
}

// DataDirFor returns the server data directory for a code-family kind:
// the configured path (resolved) when set, else <configDir>/<fallback>.
func DataDirFor(configDir, configured, fallback string) string {
	if configured == "" {
		return filepath.Join(configDir, fallback)
	}
	return ResolveFromDir(configDir, configured)
}

func displayAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "0.0.0.0" || host == "::" || host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func resolveLang(flagVal string, cfg *store.Config) (i18n.Lang, error) {
	if flagVal != "" {
		lang, ok := i18n.Parse(flagVal)
		if !ok {
			return "", fmt.Errorf(i18n.T(i18n.EN, "err.invalidLang"), flagVal)
		}
		return lang, nil
	}
	if cfg != nil {
		if lang, ok := i18n.Parse(cfg.Language); ok {
			return lang, nil
		}
	}
	return i18n.EN, nil
}
