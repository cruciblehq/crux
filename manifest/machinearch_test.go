package manifest

import "testing"

func TestMachineArchs(t *testing.T) {
	got := MachineArchs()
	if len(got) != 2 || got[0] != MachineArchARM64 || got[1] != MachineArchAMD64 {
		t.Errorf("MachineArchs() = %v, want [%s %s]", got, MachineArchARM64, MachineArchAMD64)
	}
}
