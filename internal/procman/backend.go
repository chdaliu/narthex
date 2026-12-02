package procman

import "narthex/internal/store"

// Status is the live state of a managed instance.
type Status struct {
	Alive    bool
	Healthy  bool
	MemoryKB int64
}

// StartSpec describes one instance launch. It replaces the old positional
// Start arguments so custom cards can carry their own configuration
// (program, command, port mode, proxy mode) without widening the interface
// again.
type StartSpec struct {
	// Card is the card being started (Kind, ID and custom configuration).
	Card store.Card
	// Dir is the working directory resolved by the API for built-in kinds.
	Dir string
	// Launch is the effective launch configuration. Custom cards use it
	// directly; built-in launchers use their own preset/dynamic values.
	Launch *store.LaunchConfig
}

// Backend starts, stops and inspects managed instances.
type Backend interface {
	// Start launches the app/server described by spec. The backend writes
	// logs to <log dir>/<card ID>.log and returns the runtime port (0 for
	// cards that use no port).
	Start(spec StartSpec) (pid int, port int, err error)
	// Stop terminates the instance with pid.
	Stop(pid int) error
	// Status reports the live state of the instance.
	Status(kind string, pid, port int) Status
}

// InternalAddresser is implemented by backends whose launch host depends on
// the dashboard's internal network address. DeepSeek Harness needs it
// because dsh refuses to bind a wildcard: the card's next start binds that
// address when it belongs to a local interface.
type InternalAddresser interface {
	SetInternalAddress(addr string)
}
