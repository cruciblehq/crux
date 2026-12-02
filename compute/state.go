package compute

// Lifecycle state of an instance.
type InstanceState int

const (
	StateNotCreated InstanceState = iota // Instance has not been created.
	StateStarted                         // Instance is started and cruxd answers.
	StateStopped                         // Instance exists but is not started.
)

// Canonical string representation of the state.
func (s InstanceState) String() string {
	switch s {
	case StateNotCreated:
		return "not created"
	case StateStarted:
		return "started"
	case StateStopped:
		return "stopped"
	default:
		return "unknown"
	}
}
