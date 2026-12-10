package manifest

import "testing"

func TestMachineArchs(t *testing.T) {
	got := MachineArchs()
	if len(got) != 2 || got[0] != MachineArchARM64 || got[1] != MachineArchAMD64 {
		t.Errorf("MachineArchs() = %v, want [%s %s]", got, MachineArchARM64, MachineArchAMD64)
	}
}

func TestMachineDiskFile(t *testing.T) {
	if got := MachineDiskFile(MachineArchARM64); got != "aarch64.qcow2" {
		t.Errorf("MachineDiskFile(%s) = %q, want %q", MachineArchARM64, got, "aarch64.qcow2")
	}
}

func TestMachineAgentFile(t *testing.T) {
	if got := MachineAgentFile(MachineArchAMD64); got != "cruxd-x86_64" {
		t.Errorf("MachineAgentFile(%s) = %q, want %q", MachineArchAMD64, got, "cruxd-x86_64")
	}
}
