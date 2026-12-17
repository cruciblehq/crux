package manifest

import "testing"

func TestMachineDiskFile(t *testing.T) {
	if got := MachineDiskFile(MachineArchARM64); got != "aarch64.qcow2" {
		t.Errorf("MachineDiskFile(%s) = %q, want %q", MachineArchARM64, got, "aarch64.qcow2")
	}
}
