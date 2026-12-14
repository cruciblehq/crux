package manifest

import "fmt"

// Names of the files a built resource holds next to its manifest.
const (
	ManifestFile   = "crucible.yaml" // Resource manifest.
	PlanFile       = "plan.yaml"     // Deployment plan produced by blueprint builds.
	ImageFile      = "image.tar"     // OCI image archive produced by runtime and service builds.
	WidgetMainFile = "index.js"      // JavaScript bundle produced by widget builds.
)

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

// Returns the name of the disk image a machine resource holds for arch.
func MachineDiskFile(arch MachineArch) string {
	return fmt.Sprintf("%s.qcow2", arch)
}

// Returns the name of the agent binary a machine resource holds for arch.
func MachineAgentFile(arch MachineArch) string {
	return fmt.Sprintf("cruxd-%s", arch)
}
