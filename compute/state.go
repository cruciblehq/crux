package compute

// Lifecycle state of an instance.
type InstanceState string

const (
	StateNotCreated InstanceState = "not created" // Instance has not been created.
	StateStarted    InstanceState = "started"     // Instance is started and cruxd answers.
	StateStopped    InstanceState = "stopped"     // Instance exists but is not started.
)

// Returns the state as plain text, such as "started".
func (s InstanceState) String() string {
	return string(s)
}
