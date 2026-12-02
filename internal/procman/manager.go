// Package procman spawns and supervises managed instances (the built-in
// app servers and user-defined custom commands).
package procman

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"narthex/internal/store"
)

// Manager starts and stops managed instances locally.
type Manager struct {
	// Hostname is the listen address passed to spawned servers (ComfyUI).
	// 0.0.0.0 makes them reachable from other devices.
	Hostname string
	// PortRange is the range a free port is picked from for server-kind
	// cards (ComfyUI).
	PortRange [2]int
	LogDir    string
	// OpencodeHostname is the listen address passed to the opencode web
	// server (0.0.0.0 makes it reachable from other devices).
	OpencodeHostname string
	// OpencodePortRange is the range a free port is picked from for the
	// opencode web server.
	OpencodePortRange [2]int
	// OpencodePassword is the basic-auth password (OPENCODE_SERVER_PASSWORD)
	// the opencode web server requires. Mandatory because it binds a
	// non-loopback address.
	OpencodePassword string
	// MdbookHostname is the listen address passed to mdBook servers
	// (0.0.0.0 makes them reachable from other devices).
	MdbookHostname string
	// MdbookPortRange is the range a free port is picked from for mdBook
	// servers.
	MdbookPortRange [2]int
	// GitveloHostname is the listen address passed to the GitVelo server;
	// the card opens it directly with GitVelo's own login.
	GitveloHostname string
	// GitveloPortRange is the range a free port is picked from for GitVelo
	// servers.
	GitveloPortRange [2]int
	// VscodeHostname is the listen address passed to the VS Code web
	// server (0.0.0.0 makes it reachable from other devices).
	VscodeHostname string
	// VscodePortRange is the range a free port is picked from for the
	// VS Code web server.
	VscodePortRange [2]int
	// VscodeConnectionToken is the token the web UI asks for in the browser
	// (--connection-token). Mandatory because it binds a non-loopback
	// address.
	VscodeConnectionToken string
	// VscodiumHostname is the listen address passed to the VSCodium web
	// server (0.0.0.0 makes it reachable from other devices).
	VscodiumHostname string
	// VscodiumPortRange is the range a free port is picked from for the
	// VSCodium web server.
	VscodiumPortRange [2]int
	// VscodiumConnectionToken is the token the VSCodium web UI asks for in
	// the browser (--connection-token). Mandatory because it binds a
	// non-loopback address.
	VscodiumConnectionToken string
	// VscodeDataDir is the server-side data directory for the VS Code web
	// server (--server-data-dir): remote settings and other server state
	// persist there, independent of the browser (anonymous windows cannot
	// persist browser user settings).
	VscodeDataDir string
	// VscodeMachineSettingsFile is a JSON file whose keys are seeded into
	// the VS Code server-side Machine settings on start (missing keys only).
	VscodeMachineSettingsFile string
	// VscodiumDataDir is the same server-side data directory for the
	// VSCodium web server, independent from VscodeDataDir.
	VscodiumDataDir string
	// VscodiumMachineSettingsFile is the VSCodium equivalent of
	// VscodeMachineSettingsFile, independent from it.
	VscodiumMachineSettingsFile string
	// DeepseekHostname is the concrete interface dsh binds (wildcards are
	// rejected by dsh).
	DeepseekHostname string
	// internalAddress is the dashboard's configured networking address
	// (host, optionally with a port): the address other devices use to
	// reach this machine, e.g. a Tailscale tailnet IP. dsh binds it when it
	// is an IP assigned to a local interface and DeepseekHostname is not
	// set, so the card stays reachable from the same network. Guarded by
	// internalMu because Settings can change it while cards start and poll.
	internalMu      sync.RWMutex
	internalAddress string
	// DeepseekProxied reports that a gateway fronts dsh, so the process binds
	// loopback and the gateway owns the wildcard listener.
	DeepseekProxied bool
	// DeepseekPortRange is the range a free port is picked from for the
	// DeepSeek Harness web server.
	DeepseekPortRange [2]int
	// CustomHostname is the listen address proposed to custom apps via the
	// {host} placeholder when the card opens directly.
	CustomHostname string
	// CustomPortRange is the range a free port is picked from for custom
	// cards in auto port mode.
	CustomPortRange [2]int
	// CustomPathDirs are extra directories used for bare program-name
	// lookups and prepended to the child PATH.
	CustomPathDirs []string
}

// New creates a Manager with sane defaults.
func New(hostname string, portRange [2]int, logDir string) *Manager {
	return &Manager{Hostname: hostname, PortRange: portRange, LogDir: logDir}
}

// spawn launches cmd in its own process group, appending output to
// <LogDir>/<id>.log. The child PATH always carries the well-known Homebrew
// bin directories (see childPathEnv), so Node-based CLIs resolve their
// runtime even when serve was started by launchd. Optional onExit callbacks
// run once the child has exited (stop sidecars, clean up state files).
func (m *Manager) spawn(cmd *exec.Cmd, id string, onExit ...func(pid int)) (int, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = childPathEnv(cmd.Env)

	logPath := filepath.Join(m.LogDir, id+".log")
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, fmt.Errorf("open log: %w", err)
	}
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.Stdin = nil

	if err := cmd.Start(); err != nil {
		log.Close()
		return 0, fmt.Errorf("start %s: %w", cmd.Path, err)
	}
	pid := cmd.Process.Pid
	go func() {
		cmd.Wait()
		log.Close()
		for _, fn := range onExit {
			fn(pid)
		}
	}()
	return pid, nil
}

// Stop terminates the process group of pid.
func (m *Manager) Stop(pid int) error {
	return Stop(pid)
}

// Status reports the live state of the instance with pid/port: the
// process must be alive and its web service must answer on the port.
func (m *Manager) Status(kind string, pid, port int) Status {
	st := Status{Alive: Alive(pid)}
	if st.Alive {
		// A wildcard bind is reached through loopback; a concrete listen
		// address must be dialed directly. DeepSeek Harness needs the
		// concrete interface dsh actually bound. A card with no port
		// (custom PortMode=none) is healthy as long as it lives.
		if port > 0 {
			st.Healthy = Healthy(m.healthHost(kind), port)
		} else {
			st.Healthy = true
		}
		st.MemoryKB, _ = MemoryKB(pid)
	}
	return st
}

func (m *Manager) healthHost(kind string) string {
	if kind == store.KindDeepseek {
		return DeepseekBindHost(m.DeepseekHostname, m.internalAddressValue(), m.DeepseekProxied)
	}
	host := ""
	switch kind {
	case store.KindComfyUI:
		host = m.Hostname
	case store.KindOpencode:
		host = m.OpencodeHostname
	case store.KindMdbook:
		host = m.MdbookHostname
	case store.KindGitvelo:
		host = m.GitveloHostname
	case store.KindVSCode:
		host = m.VscodeHostname
	case store.KindVSCodium:
		host = m.VscodiumHostname
	case store.KindCustom:
		host = m.CustomHostname
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "localhost" {
		return "127.0.0.1"
	}
	return host
}

// SetInternalAddress records the dashboard's internal network address. It
// takes effect on the next DeepSeek Harness start, so changing Settings does
// not require restarting narthex itself.
func (m *Manager) SetInternalAddress(addr string) {
	m.internalMu.Lock()
	m.internalAddress = addr
	m.internalMu.Unlock()
}

// internalAddressValue returns the current internal network address.
func (m *Manager) internalAddressValue() string {
	m.internalMu.RLock()
	defer m.internalMu.RUnlock()
	return m.internalAddress
}

// Stop terminates the process group: SIGTERM, then SIGKILL after a grace
// period of 5 seconds. If the recorded process group no longer exists
// (ESRCH), it falls back to signalling the pid directly.
func Stop(pid int) error {
	if pid <= 0 {
		return nil
	}
	err := syscall.Kill(-pid, syscall.SIGTERM)
	if err != nil && err != syscall.ESRCH {
		return err
	}
	if err == syscall.ESRCH {
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
			return err
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !Alive(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	err = syscall.Kill(-pid, syscall.SIGKILL)
	if err == syscall.ESRCH {
		err = syscall.Kill(pid, syscall.SIGKILL)
	}
	if err != nil && err != syscall.ESRCH {
		return err
	}
	return nil
}

// Alive reports whether the process with pid exists.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
