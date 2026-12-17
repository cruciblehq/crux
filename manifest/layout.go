package manifest

import "fmt"

// Names of the files a built resource holds next to its manifest.
const (
	ManifestFile = "crucible.yaml" // Resource manifest.
	PlanFile     = "plan.yaml"     // Deployment plan produced by blueprint builds.
	ImageFile    = "image.tar"     // OCI image archive produced by runtime and service builds.
)

// Returns the name of the disk image a machine resource holds for arch.
func MachineDiskFile(arch MachineArch) string {
	return fmt.Sprintf("%s.qcow2", arch)
}
