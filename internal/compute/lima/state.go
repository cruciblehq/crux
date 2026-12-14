package lima

// Lifecycle state of the Lima VM (without regard to cruxd inside it).
type InstanceState string

const (
	StateNotCreated InstanceState = "not created" // VM does not exist.
	StateStarted    InstanceState = "started"     // VM is started.
	StateStopped    InstanceState = "stopped"     // VM exists but is stopped.
)
