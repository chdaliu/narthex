package procman

import (
	"fmt"
	"os"
	"strconv"
)

// startGitvelo launches the GitVelo web service from the `gitvelo` CLI.
//
// GitVelo authenticates its web UI with its own cookie session. Narthex no
// longer fronts it with a reverse proxy, so the child always keeps its
// login and binds the configured address; the card opens the direct port.
//
// The working directory dir is the user's home. The child runs in its own
// process group with output appended to <LogDir>/<id>.log (see spawn).
func prepareGitvelo(m *Manager, spec StartSpec) (PreparedLaunch, error) {
	bin := DetectGitvelo()
	if bin == "" {
		return PreparedLaunch{}, fmt.Errorf("GitVelo CLI (gitvelo) not found in PATH")
	}
	port, err := freePortIn(m.GitveloPortRange)
	if err != nil {
		return PreparedLaunch{}, err
	}
	host := m.GitveloHostname
	if host == "" {
		host = "127.0.0.1"
	}
	args := []string{"serve", "--host", host, "--port", strconv.Itoa(port)}
	return PreparedLaunch{Path: bin, Args: args, Dir: spec.Dir, Port: port}, nil
}

// DetectGitvelo returns the path to the GitVelo CLI (`gitvelo`), or "" when
// it is not installed. Resolution order: NARTHEX_GITVELO_BIN (test/container
// override), then the `gitvelo` executable on PATH or in a well-known
// Homebrew bin directory (see lookPath).
func DetectGitvelo() string {
	if v := os.Getenv("NARTHEX_GITVELO_BIN"); v != "" {
		return v
	}
	return lookPath("gitvelo")
}
