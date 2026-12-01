// Command narthex is a lightweight web dashboard to launch and manage
// local desktop apps and web services.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"narthex/internal/account"
	"narthex/internal/api"
	"narthex/internal/auth"
	"narthex/internal/autostart"
	"narthex/internal/engine"
	"narthex/internal/i18n"
	"narthex/internal/netutil"
	"narthex/internal/restart"
	"narthex/internal/secretbox"
	"narthex/internal/store"
	"narthex/internal/termios"
)

// var (not const) so release builds can inject the tag via -ldflags -X main.version=
var version = "0.0.1"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, i18n.T(i18n.EN, "usage"), version, filepath.Join(store.Dir(), store.ConfigFile))
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve", "start":
		err = cmdServe(os.Args[2:])
	case "setup":
		err = cmdSetup(os.Args[2:])
	case "passwd":
		err = cmdPasswd(os.Args[2:])
	case "reset-auth":
		err = cmdResetAuth(os.Args[2:])
	case "autostart":
		err = cmdAutostart(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Println("narthex", version)
	case "help", "-h", "--help":
		fmt.Fprint(os.Stderr, i18n.T(i18n.EN, "usage"), version, filepath.Join(store.Dir(), store.ConfigFile))
	default:
		fmt.Fprint(os.Stderr, i18n.T(i18n.EN, "usage"), version, filepath.Join(store.Dir(), store.ConfigFile))
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// resolveLang picks the language: --lang flag wins, then config, then en.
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

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	configPath := fs.String("config", filepath.Join(store.Dir(), store.ConfigFile), "config file path")
	portOverride := fs.Int("port", 0, "override listen port")
	hostnameFlag := fs.String("hostname", "", "override listen hostname (e.g. 0.0.0.0 for LAN access)")
	langFlag := fs.String("lang", "", "language: en | zh-CN | zh-TW")
	fs.Parse(args)

	var restartFn func()
	restartFn = func() {
		spec := autostart.Spec{Kind: autostart.KindServe, ConfigPath: *configPath}
		if st, err := autostart.Status(spec); err == nil && st.Installed && st.Loaded {
			if err := autostart.Restart(spec); err == nil {
				return
			}
		}
		if err := restart.Self(); err != nil {
			fmt.Fprintln(os.Stderr, "restart:", err)
		}
	}
	e, err := engine.Start(engine.Options{
		ConfigPath: *configPath,
		Port:       *portOverride,
		Hostname:   *hostnameFlag,
		Lang:       *langFlag,
		Restart:    restartFn,
	})
	if err != nil {
		var running *engine.AlreadyRunningError
		if errors.As(err, &running) {
			lang, langErr := resolveLang(*langFlag, nil)
			if langErr != nil {
				lang = i18n.EN
			}
			addr := running.URL
			if u, parseErr := url.Parse(running.URL); parseErr == nil && u.Host != "" {
				addr = u.Host
			}
			fmt.Println(fmt.Sprintf(i18n.T(lang, "msg.alreadyRunning"), addr))
			return nil
		}
		return err
	}
	defer e.Shutdown()

	lang, err := resolveLang(*langFlag, e.Config)
	if err != nil {
		return err
	}
	L := func(key string, args ...any) string {
		msg := i18n.T(lang, key)
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}
	if e.Info.FirstRun {
		fmt.Println(L("msg.firstRunSetup", *configPath))
		fmt.Println(L("msg.passwordGenerated", e.Info.GeneratedPassword))
		fmt.Println(L("msg.username", store.DefaultUsername))
	}
	if e.Info.GeneratedOpencodePassword != "" {
		fmt.Println(L("msg.opencodePassword", e.Info.GeneratedOpencodePassword))
	}
	if e.Info.GeneratedVscodeToken != "" {
		fmt.Println(L("msg.vscodeToken", e.Info.GeneratedVscodeToken))
	}
	if e.Info.GeneratedVscodiumToken != "" {
		fmt.Println(L("msg.vscodiumToken", e.Info.GeneratedVscodiumToken))
	}

	labels := e.Info.DetectedApps
	if len(labels) == 0 {
		labels = []string{L("msg.appsNone")}
	}
	fmt.Println(L("msg.appsDetected", strings.Join(labels, ", ")))
	fmt.Println(L("msg.listening", version, e.Address))
	if !api.IsLoopback(e.Config.Hostname) {
		fmt.Println(L("warn.insecureHTTP", e.Address))
		// 0.0.0.0 is a listen address, not a visitable one: print the real
		// LAN addresses other devices (or a tunnel) should use.
		for _, lan := range netutil.LANIPv4s() {
			fmt.Println(L("msg.lanAccess", net.JoinHostPort(lan, strconv.Itoa(e.Config.Port))))
		}
	}
	if e.Service.GatewayPort > 0 {
		fmt.Println(L("msg.opencodeGateway", displayAddr(e.Config.Hostname, e.Service.GatewayPort)))
	}
	if e.Service.GitveloGatewayPort > 0 {
		fmt.Println(L("msg.gitveloGateway", displayAddr(e.Config.Hostname, e.Service.GitveloGatewayPort)))
	}
	if e.Service.DeepseekGatewayPort > 0 {
		fmt.Println(L("msg.deepseekGateway", displayAddr(e.Config.Hostname, e.Service.DeepseekGatewayPort)))
	}
	return e.Serve()
}

// displayAddr returns a browser-usable address for messages: wildcard
// bind addresses (0.0.0.0 / ::) are shown as 127.0.0.1.
func displayAddr(host string, port int) string {
	if host == "0.0.0.0" || host == "::" || host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func cmdAutostart(args []string) error {
	// The action (install|uninstall|status) must be the first positional
	// arg, before any flags — Go's flag package stops at the first
	// non-flag token, so `narthex autostart install --lang` parses
	// correctly while `--lang install` would not.
	if len(args) == 0 {
		return fmt.Errorf("%s", i18n.T(i18n.EN, "err.autostartMissingAction"))
	}
	action := args[0]
	switch action {
	case "install", "uninstall", "status":
	default:
		return fmt.Errorf(i18n.T(i18n.EN, "err.autostartUnknownAction"), action)
	}

	fs := flag.NewFlagSet("autostart", flag.ExitOnError)
	configPath := fs.String("config", filepath.Join(store.Dir(), store.ConfigFile), "config file path")
	langFlag := fs.String("lang", "", "language: en | zh-CN | zh-TW")
	fs.Parse(args[1:])

	cfg, err := store.LoadConfig(*configPath)
	if err != nil {
		// Status does not need a config to inspect the plist; only install
		// needs one because the launched binary will fail to start without
		// it. Load what we can for language resolution.
		cfg = store.DefaultConfig()
	}
	lang, err := resolveLang(*langFlag, cfg)
	if err != nil {
		return err
	}
	L := func(key string, args ...any) string {
		msg := i18n.T(lang, key)
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}

	spec := autostart.Spec{
		Kind:       autostart.KindServe,
		ConfigPath: *configPath,
	}
	if err := autostart.Validate(spec); err != nil {
		return err
	}

	// Install needs the config file to exist: a plist that points at a
	// missing config will fail to start at boot. Status/Uninstall tolerate
	// a missing config (they only inspect/remove the plist).
	if action == "install" {
		if _, statErr := os.Stat(*configPath); statErr != nil {
			return fmt.Errorf(L("err.autostartMissingConfig"), *configPath)
		}
		// A brew services job would double-start serve alongside ours.
		if autostart.BrewManaged() {
			return fmt.Errorf("%s", L("err.autostartBrewManaged"))
		}
	}

	switch action {
	case "install":
		st, err := autostart.Install(spec)
		if err != nil {
			if errors.Is(err, autostart.ErrUnsupportedOS) {
				return fmt.Errorf("%s", L("err.autostartUnsupportedOS"))
			}
			return fmt.Errorf(L("err.autostartInstallFailed"), err)
		}
		fmt.Println(L("msg.autostartInstalled", "narthex "+spec.Kind, L("msg.autostartLogin"), st.PlistPath))
	case "uninstall":
		if _, err := autostart.Uninstall(spec); err != nil {
			if errors.Is(err, autostart.ErrUnsupportedOS) {
				return fmt.Errorf("%s", L("err.autostartUnsupportedOS"))
			}
			return fmt.Errorf(L("err.autostartInstallFailed"), err)
		}
		fmt.Println(L("msg.autostartUninstalled", "narthex "+spec.Kind))
	case "status":
		st, err := autostart.Status(spec)
		if err != nil {
			if errors.Is(err, autostart.ErrUnsupportedOS) {
				return fmt.Errorf("%s", L("err.autostartUnsupportedOS"))
			}
			return err
		}
		if st.Installed {
			fmt.Println(L("msg.autostartStatusOn", "narthex "+spec.Kind, st.PlistPath))
		} else {
			fmt.Println(L("msg.autostartStatusOff", "narthex "+spec.Kind))
		}
	}
	return nil
}

func cmdPasswd(args []string) error {
	fs := flag.NewFlagSet("passwd", flag.ExitOnError)
	configPath := fs.String("config", filepath.Join(store.Dir(), store.ConfigFile), "config file path")
	password := fs.String("password", "", "password (non-interactive)")
	random := fs.Bool("random", false, "generate a random password")
	langFlag := fs.String("lang", "", "language: en | zh-CN | zh-TW")
	fs.Parse(args)

	cfg, err := store.LoadConfig(*configPath)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.EN, "err.loadConfig"), *configPath, err)
	}
	lang, err := resolveLang(*langFlag, cfg)
	if err != nil {
		return err
	}
	L := func(key string, args ...any) string {
		msg := i18n.T(lang, key)
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}

	generated := ""
	switch {
	case *random:
		generated = auth.GeneratePassword(16)
	case *password != "":
		generated = *password
	default:
		pw, err := promptPassword(lang)
		if err != nil {
			return err
		}
		generated = pw
	}
	if len(generated) < 6 {
		return fmt.Errorf("%s", L("err.passwordTooShort"))
	}

	hash, err := auth.HashPassword(generated)
	if err != nil {
		return fmt.Errorf(L("err.hashPassword"), err)
	}
	cfg.PasswordHash = hash
	username, err := account.ResolveUsername(cfg)
	if err != nil {
		return err
	}
	if err := account.RotateSecret(cfg, username); err != nil {
		return fmt.Errorf(L("err.saveConfig"), err)
	}

	if err := store.SaveConfig(*configPath, cfg); err != nil {
		return fmt.Errorf(L("err.saveConfig"), err)
	}

	if *password != "" || *random {
		fmt.Println(L("msg.newPasswordGenerated", generated))
	}
	fmt.Println(L("msg.passwordUpdated"))
	return nil
}

func cmdResetAuth(args []string) error {
	fs := flag.NewFlagSet("reset-auth", flag.ExitOnError)
	configPath := fs.String("config", filepath.Join(store.Dir(), store.ConfigFile), "config file path")
	username := fs.String("username", store.DefaultUsername, "username (default: narthex)")
	password := fs.String("password", "", "password (non-interactive)")
	random := fs.Bool("random", false, "generate a random password")
	langFlag := fs.String("lang", "", "language: en | zh-CN | zh-TW")
	fs.Parse(args)

	cfg, err := store.LoadConfig(*configPath)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.EN, "err.loadConfig"), *configPath, err)
	}
	lang, err := resolveLang(*langFlag, cfg)
	if err != nil {
		return err
	}
	L := func(key string, args ...any) string {
		msg := i18n.T(lang, key)
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}
	if len(*username) == 0 || len(*username) > 32 {
		return fmt.Errorf("%s", L("err.usernameInvalid"))
	}

	generated := ""
	switch {
	case *random:
		generated = auth.GeneratePassword(16)
	case *password != "":
		generated = *password
	default:
		pw, err := promptPassword(lang)
		if err != nil {
			return err
		}
		generated = pw
	}
	if len(generated) < 6 {
		return fmt.Errorf("%s", L("err.passwordTooShort"))
	}

	hash, err := auth.HashPassword(generated)
	if err != nil {
		return fmt.Errorf(L("err.hashPassword"), err)
	}
	cfg.PasswordHash = hash
	if err := account.RotateSecret(cfg, *username); err != nil {
		return fmt.Errorf(L("err.saveConfig"), err)
	}
	if err := store.SaveConfig(*configPath, cfg); err != nil {
		return fmt.Errorf(L("err.saveConfig"), err)
	}

	if *password != "" || *random {
		fmt.Println(L("msg.newPasswordGenerated", generated))
	}
	fmt.Println(L("msg.username", *username))
	fmt.Println(L("msg.authReset"))
	return nil
}

func cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	configPath := fs.String("config", filepath.Join(store.Dir(), store.ConfigFile), "config file path")
	password := fs.String("password", "", "password (non-interactive)")
	random := fs.Bool("random", false, "generate a random password")
	force := fs.Bool("force", false, "overwrite existing config")
	langFlag := fs.String("lang", "", "language: en | zh-CN | zh-TW")
	username := fs.String("username", store.DefaultUsername, "username (default: narthex)")
	fs.Parse(args)

	lang, err := resolveLang(*langFlag, nil)
	if err != nil {
		return err
	}
	L := func(key string, args ...any) string {
		msg := i18n.T(lang, key)
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}

	if _, err := os.Stat(*configPath); err == nil && !*force {
		return fmt.Errorf(L("err.configExists"), *configPath)
	}

	cfg := store.DefaultConfig()
	cfg.Language = string(lang)

	generated := ""
	switch {
	case *random:
		generated = auth.GeneratePassword(16)
	case *password != "":
		generated = *password
	default:
		pw, err := promptPassword(lang)
		if err != nil {
			return err
		}
		generated = pw
	}
	if len(generated) < 6 {
		return fmt.Errorf("%s", L("err.passwordTooShort"))
	}

	hash, err := auth.HashPassword(generated)
	if err != nil {
		return fmt.Errorf(L("err.hashPassword"), err)
	}
	cfg.PasswordHash = hash
	cfg.SessionSecret = store.RandomID(32)
	enc, err := secretbox.Encrypt(cfg.SessionSecret, *username)
	if err != nil {
		return fmt.Errorf("%s", i18n.T(lang, "err.usernameInvalid"))
	}
	cfg.UsernameEnc = enc

	dir := filepath.Dir(*configPath)
	if err := store.EnsureDir(dir); err != nil {
		return err
	}
	if err := store.SaveConfig(*configPath, cfg); err != nil {
		return fmt.Errorf(L("err.saveConfig"), err)
	}

	if *password != "" || *random {
		fmt.Println(L("msg.passwordGenerated", generated))
	}
	fmt.Println(L("msg.configWritten", *configPath))
	fmt.Println(L("msg.username", *username))
	fmt.Println(L("msg.startServer", *configPath))
	return nil
}

func promptPassword(lang i18n.Lang) (string, error) {
	pw, err := termios.ReadPassword(i18n.T(lang, "prompt.password"))
	if err != nil {
		return "", fmt.Errorf(i18n.T(lang, "err.readPassword"), err)
	}
	again, err := termios.ReadPassword(i18n.T(lang, "prompt.passwordAgain"))
	if err != nil {
		return "", fmt.Errorf(i18n.T(lang, "err.readPassword"), err)
	}
	if pw != again {
		return "", fmt.Errorf("%s", i18n.T(lang, "err.passwordMismatch"))
	}
	return pw, nil
}
