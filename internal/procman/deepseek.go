package procman

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"narthex/internal/netutil"
)

// deepseekProfilePatch pins the in-app directory browser for the web
// profile. The adaptive directory picker chooses the OS-native chooser on a
// local macOS host, which shows an NSOpenPanel on the machine's display —
// unreachable from a browser session (and invisible to remote clients).
// The auto row's own docs name composing the browse backend and its client
// surface directly as the supported way to pin an interaction.
const deepseekProfilePatch = `# Narthex: use the in-app directory browser instead of the host display's
# native chooser, which a browser session cannot reach reliably.
- id: directory-picker
  disabled: true
- insert:
    - id: directory-picker-browse
      name: '@deepseek-ai/dsh-host-directory-picker-browse'
    - id: ui-directory-picker-browse
      name: '@deepseek-ai/dsh-client-ui-directory-picker-browse'
`

// prepareDeepseek launches the DeepSeek Harness web UI from the dsh CLI:
// `dsh --profile web --patch <narthex overlay> --host <hostname> --port <n>
// --no-open`. The overlay pins the browse directory picker. The CLI prints
// a per-process launch token (`...?token=...`) that the card URL includes;
// tokens are never persisted.
//
// The working directory dir is the user's home: the web UI lets users pick
// a workspace.
func prepareDeepseek(m *Manager, spec StartSpec) (PreparedLaunch, error) {
	bin := DetectDeepseek()
	if bin == "" {
		return PreparedLaunch{}, fmt.Errorf("DeepSeek Harness CLI (dsh) not found")
	}
	patchPath, err := writeDeepseekPatch(m.LogDir)
	if err != nil {
		return PreparedLaunch{}, err
	}
	port, err := freePortIn(m.DeepseekPortRange)
	if err != nil {
		return PreparedLaunch{}, err
	}
	host := DeepseekBindHost(m.DeepseekHostname, m.internalAddressValue(), m.DeepseekProxied)
	return PreparedLaunch{Path: bin, Args: deepseekArgs(port, patchPath, host), Dir: spec.Dir, Port: port}, nil
}

// writeDeepseekPatch materializes the profile overlay in the log directory
// (0600) so every launch uses the same browse-picker composition. The file
// is rewritten only when its content differs.
func writeDeepseekPatch(dir string) (string, error) {
	path := filepath.Join(dir, "dsh-web.patch.yml")
	if b, err := os.ReadFile(path); err == nil && string(b) == deepseekProfilePatch {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create dsh patch dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(deepseekProfilePatch), 0o600); err != nil {
		return "", fmt.Errorf("write dsh patch: %w", err)
	}
	return path, nil
}

// DeepseekBindHost resolves the concrete interface for dsh. dsh rejects
// wildcards (it answers `--host 0.0.0.0 ... is not supported`), so the bind
// must name one concrete address:
//
//  1. an explicit DeepseekHostname wins;
//  2. the configured networking address (the dashboard's "internal network
//     address") is bound when it is an IP assigned to a local interface — a
//     kernel-level tunnel such as native Tailscale, or the LAN address;
//  3. a configured address that no interface owns is still honored as the
//     card URL, but the process binds loopback: dsh cannot listen on an
//     absent address, and loopback is where a userspace tunnel (Tailscale
//     inside a packet tunnel, for example) hands inbound tailnet traffic;
//  4. without a networking address the first LAN IPv4 keeps the card
//     reachable from other devices;
//  5. otherwise loopback.
func DeepseekBindHost(configured, internalAddress string, proxied bool) string {
	if proxied {
		// A gateway owns the wildcard listener; dsh stays on loopback.
		return "127.0.0.1"
	}
	if configured != "" && configured != "0.0.0.0" && configured != "::" && configured != "*" {
		return configured
	}
	if host := netutil.HostOf(internalAddress); host != "" {
		if netutil.IsLocalIP(host) {
			return host
		}
		return "127.0.0.1"
	}
	if ips := netutil.LANIPv4s(); len(ips) > 0 {
		return ips[0]
	}
	return "127.0.0.1"
}

// deepseekArgs returns the arguments that start the DeepSeek Harness web
// server. `--no-open` keeps the CLI from opening a browser tab on the host;
// the card's "Open" button is the entry point.
func deepseekArgs(port int, patchPath, host string) []string {
	return []string{"--profile", "web", "--patch", patchPath, "--host", host, "--port", strconv.Itoa(port), "--no-open"}
}

// DetectDeepseek returns the path to the DeepSeek Harness CLI (`dsh`), or ""
// when it is not installed. Resolution order: NARTHEX_DEEPSEEK_BIN
// (test/container override), the `dsh` executable on PATH or in a well-known
// Homebrew bin directory (see lookPath), then the CLI bundled inside the
// DeepSeek Harness desktop app installed by the Homebrew cask.
func DetectDeepseek() string {
	if v := os.Getenv("NARTHEX_DEEPSEEK_BIN"); v != "" {
		return v
	}
	if p := lookPath("dsh"); p != "" {
		return p
	}
	return deepseekAppBundleCLI()
}

// deepseekAppBundleCLI resolves the CLI shipped inside DeepSeek Harness.app.
// The cask installs only the app; without this fallback the kind would never
// be detected after a plain `brew install --cask deepseek-harness`.
//
// NARTHEX_DEEPSEEK_APP_DIR overrides the bundle directory (same convention
// as NARTHEX_COMFY_APP_DIR); when set it is the only candidate, so a test or
// container can point it at an empty directory to disable detection.
func deepseekAppBundleCLI() string {
	var bundles []string
	if v := os.Getenv("NARTHEX_DEEPSEEK_APP_DIR"); v != "" {
		bundles = append(bundles, v)
	} else {
		bundles = append(bundles, filepath.Join("/Applications", "DeepSeek Harness.app"))
		if home, err := os.UserHomeDir(); err == nil {
			bundles = append(bundles, filepath.Join(home, "Applications", "DeepSeek Harness.app"))
		}
	}
	for _, bundle := range bundles {
		cli := filepath.Join(bundle, "Contents", "Resources", "runtime", "cli", "bin", "dsh")
		if st, err := os.Stat(cli); err == nil && !st.IsDir() {
			return cli
		}
	}
	return ""
}

// deepseekTokenRe matches the launch URL the dsh CLI prints once the server
// listens: `dsh web: http://127.0.0.1:<port>/?token=<43-char token>`.
var deepseekTokenRe = regexp.MustCompile(`dsh web:\s+https?://\S+[?&]token=([A-Za-z0-9_-]+)`)

// DeepseekToken returns the last launch token printed after byte offset from
// in the log file at logPath, or "" when none has been printed yet. The dsh
// launch token is per process, so callers must pass the log offset recorded
// before spawning the current instance; a zero/negative from reads the whole
// file (the fallback after a narthex restart re-associates a running child).
func DeepseekToken(logPath string, from int64) string {
	f, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	if from > 0 {
		if st, err := f.Stat(); err == nil {
			if st.Size() < from {
				from = 0
			}
		}
		if _, err := f.Seek(from, io.SeekStart); err != nil {
			return ""
		}
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return ""
	}
	matches := deepseekTokenRe.FindAllSubmatch(b, -1)
	if len(matches) == 0 {
		return ""
	}
	return string(matches[len(matches)-1][1])
}
