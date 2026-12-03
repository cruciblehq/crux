package manifest

// Holds configuration specific to machine resources.
//
// A machine resource holds, for each architecture in [MachineArchs], a disk
// image ([MachineDiskFile]) and the agent binary ([MachineAgentFile]) that
// instances booted from it run.
type Machine struct {
}

// Validates the machine configuration.
func (m *Machine) Validate() error {
	return nil
}
