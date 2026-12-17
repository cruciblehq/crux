package compute

// An instance's lifecycle state.
type InstanceState string

const (
	StateNotCreated InstanceState = "not created" // Instance has not been created.
	StateRunning    InstanceState = "running"     // Instance runs.
	StateStopped    InstanceState = "stopped"     // Instance exists but is not running.
)

// Returns the state as plain text, such as "running".
func (s InstanceState) String() string {
	return string(s)
}
