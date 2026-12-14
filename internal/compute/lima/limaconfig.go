//go:build darwin || linux

package lima

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"text/template"

	"github.com/cruciblehq/crux/crux/dirs"
	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

const (

	// Fixed resource allocation for the local shared VM.
	//
	// The local provider runs all services inside a single Lima VM, so it uses
	// these fixed values as a baseline and ignores the sizing in the instance
	// info. Cloud providers map that info to an instance type.
	defaultLimaCPUs      = 2  // Virtual CPUs allocated to the local VM.
	defaultLimaMemoryGiB = 2  // Memory in GiB allocated to the local VM.
	defaultLimaDiskGiB   = 10 // Disk size in GiB allocated to the local VM.

	// Mount point of the machine resource directory inside the Lima VM.
	guestMachineDir = "/mnt/crucible/machine"

	// Path inside the VM where the enrollment data is written for cruxd.
	guestEnrollmentPath = "/etc/crucible/enrollment.json"

	// Lima configuration file in the VM directory.
	limaConfigFile = "lima.yaml"
)

const (
	descConfigureLima     = "cannot configure local environment"
	reasonWriteLimaConfig = "the configuration file %s could not be written"
)

// Path to the Lima YAML configuration file for the shared crux VM.
func limaConfigPath() string {
	return filepath.Join(dirs.LimaHome(), limaConfigFile)
}

// Lima YAML configuration template.
//
// Each platform file parses its own embedded template file into it.
var limaConfigTemplate *template.Template

// Values injected into the Lima YAML template.
//
// Sizing values (CPUs, Memory, and Disk) are fixed, because the local
// provider ignores the sizing in the instance info. These values are
// passed directly to the hypervisor without being validated against host
// resources, so they are minimum requirements (defaultLimaCPUs,
// defaultLimaMemoryGiB, and defaultLimaDiskGiB). ImagePath is the local path
// to the machine disk image, which is downloaded from the Crucible registry
// and cached locally if not already cached. The machine directory holding the
// image also holds the cruxd binary; it is mounted read-only into the VM so
// the Lima provision script can install and start cruxd, whose port is forwarded
// to the host. Enrollment is written into the VM at EnrollmentPath on every
// boot; cruxd deletes it once enrolled. The config file is readable only by
// the user, because it holds the enrollment token.
type limaConfig struct {
	Arch            string // Lima architecture identifier ("aarch64" or "x86_64").
	CPUs            int    // Number of virtual CPUs (defaultLimaCPUs).
	Memory          string // Memory allocation (defaultLimaMemoryGiB with "GiB" suffix).
	Disk            string // Disk size (defaultLimaDiskGiB with "GiB" suffix).
	ImagePath       string // Local path to the cached machine disk image.
	MachineDir      string // Host directory of the extracted machine resource.
	GuestMachineDir string // Mount point of MachineDir inside the VM.
	CruxdBinary     string // Path inside the VM to the cruxd binary for the VM's architecture.
	CruxdPort       int    // Port cruxd listens on, forwarded to the same port on the host.
	EnrollmentPath  string // Path inside the VM where the enrollment data is written; cruxd gets it from its --enrollment flag.
	Enrollment      string // Enrollment data as a single line of JSON.
}

// Builds the Lima YAML configuration template data.
//
// Targets the host's native architecture and uses defaults for CPU, memory,
// and disk allocation. The VM boots from the machine disk image at imagePath.
// containerd runs as a system service inside the VM. cruxd is installed from
// the directory holding imagePath and its port is forwarded to the host.
// enrollment is the instance's enrollment data. Does not touch the filesystem.
func buildLimaConfig(imagePath string, enrollment []byte) limaConfig {
	return limaConfig{
		Arch:            limaArch(),
		CPUs:            defaultLimaCPUs,
		Memory:          fmt.Sprintf("%dGiB", defaultLimaMemoryGiB),
		Disk:            fmt.Sprintf("%dGiB", defaultLimaDiskGiB),
		ImagePath:       imagePath,
		MachineDir:      filepath.Dir(imagePath),
		GuestMachineDir: guestMachineDir,
		CruxdBinary:     path.Join(guestMachineDir, manifest.MachineAgentFile(manifest.MachineArch(limaArch()))),
		CruxdPort:       agent.DefaultPort,
		EnrollmentPath:  guestEnrollmentPath,
		Enrollment:      string(enrollment),
	}
}

// Writes the Lima YAML configuration file and returns its path.
//
// The configuration is generated with [buildLimaConfig] and rendered using
// [limaConfigTemplate]. The file is written to disk so it can be read by
// limactl when creating the VM. The file and the Lima home holding it are
// readable only by the user, because Lima keeps copies of the configuration,
// with the enrollment token, in that home. An existing file is replaced.
// Returns the path to the file that was generated.
func generateLimaConfig(imagePath string, enrollment []byte) (string, error) {
	configPath := limaConfigPath()
	if err := prepareLimaHome(filepath.Dir(configPath)); err != nil {
		return "", err
	}
	if err := writeLimaConfig(configPath, buildLimaConfig(imagePath, enrollment)); err != nil {
		return "", err
	}
	return configPath, nil
}

// Creates home, the Lima home, when it is missing, and makes it reachable only
// by the user.
func prepareLimaHome(home string) error {
	if err := os.MkdirAll(home, file.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descConfigureLima).
			Reason("the configuration directory %s could not be created", home).
			Err()
	}
	if err := os.Chmod(home, file.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descConfigureLima).
			Reason("access to the configuration directory %s could not be restricted", home).
			Err()
	}
	return nil
}

// Renders data with [limaConfigTemplate] into the file at path, readable only
// by the user.
//
// The file is replaced atomically, so it never holds a partial configuration.
func writeLimaConfig(path string, data limaConfig) error {
	f, err := file.CreateAtomic(filepath.Dir(path), file.OwnerFileMode)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descConfigureLima).
			Reason(reasonWriteLimaConfig, path).
			Err()
	}
	defer f.Abort()
	if err := limaConfigTemplate.Execute(f, data); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descConfigureLima).
			Reason(reasonWriteLimaConfig, path).
			Err()
	}
	if err := f.Commit(path); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descConfigureLima).
			Reason(reasonWriteLimaConfig, path).
			Err()
	}
	return nil
}
