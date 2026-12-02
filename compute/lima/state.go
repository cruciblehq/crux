package lima

// Lifecycle state of the Lima VM (without regard to cruxd inside it).
type InstanceState int

const (
	StateNotCreated InstanceState = iota // VM does not exist.
	StateStarted                         // VM is started.
	StateStopped                         // VM exists but is stopped.
)
