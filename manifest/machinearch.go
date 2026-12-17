package manifest

// Architecture for a machine resource.
type MachineArch string

// Architectures every machine resource ships for.
const (
	MachineArchARM64 MachineArch = "aarch64" // 64-bit ARM.
	MachineArchAMD64 MachineArch = "x86_64"  // 64-bit x86.
)

// Returns the architectures every machine resource ships for.
func MachineArchs() []MachineArch {
	return []MachineArch{MachineArchARM64, MachineArchAMD64}
}
