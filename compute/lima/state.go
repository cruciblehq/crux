package lima

// The Lima VM's lifecycle state (without regard to cruxd inside it).
type InstanceState string

const (
	StateNotCreated InstanceState = "not created" // VM does not exist.
	StateRunning    InstanceState = "running"     // VM is running.
	StateStopped    InstanceState = "stopped"     // VM exists but is stopped.
)
