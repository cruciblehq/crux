//go:build darwin || linux

package lima

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"text/template"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Path inside the VM where the instance's user data is written on every
// boot, readable only by root. The machine image reads it from there.
const UserDataPath = "/etc/crucible/user-data"

const (

	// Fixed resource allocation for the local shared VM.
	//
	// The local provider runs all services inside a single Lima VM, so it uses
	// these fixed values as a baseline and ignores the sizing in the instance
	// information. Cloud providers map that information to an instance type.
	defaultLimaCPUs      = 2  // Virtual CPUs allocated to the local VM.
	defaultLimaMemoryGiB = 2  // Memory in GiB allocated to the local VM.
	defaultLimaDiskGiB   = 10 // Disk size in GiB allocated to the local VM.

	// Lima configuration file in the VM directory.
	limaConfigFile = "lima.yaml"
)

// Description and reason of failures to prepare the Lima home directory and
// write its configuration file, with %s for the file's path.
const (
	descConfigureLima     = "failed to configure local environment"
	reasonWriteLimaConfig = "the configuration file %s could not be written"
)

// Path to v's Lima YAML configuration file.
func (v *VM) limaConfigPath() string {
	return filepath.Join(v.home, limaConfigFile)
}

// Lima YAML configuration template.
//
// Each platform file parses its own embedded template file into it.
var limaConfigTemplate *template.Template

// Values injected into the Lima YAML template.
//
// Sizing values (CPUs, Memory, and Disk) are fixed, because the local provider
// ignores the sizing in the instance information. These values are passed
// directly to the hypervisor without being validated against host resources,
// so they are minimum requirements (defaultLimaCPUs, defaultLimaMemoryGiB, and
// defaultLimaDiskGiB). The VM boots from the disk image at ImagePath, gets the
// user data at UserDataPath on every boot, and has each port in Ports forwarded
// to the same port on this computer. The configuration file is readable only
// by the user, because it holds the user data.
type limaConfig struct {
	Arch         string // Lima architecture identifier ("aarch64" or "x86_64").
	CPUs         int    // Number of virtual CPUs (defaultLimaCPUs).
	Memory       string // Memory allocation (defaultLimaMemoryGiB with "GiB" suffix).
	Disk         string // Disk size (defaultLimaDiskGiB with "GiB" suffix).
	ImagePath    string // Local path to the disk image.
	UserDataPath string // Path inside the VM where the user data is written ([UserDataPath]).
	UserData     string // User data as a quoted YAML string; empty when there is none.
	Ports        []int  // Ports of the VM forwarded to the same ports on this computer.
}

// Builds the Lima YAML configuration template data.
//
// Targets the host's native architecture and uses defaults for CPU, memory,
// and disk allocation. The VM boots from the disk image at imagePath, gets
// userData, and has ports forwarded. Does not touch the filesystem.
func buildLimaConfig(imagePath string, userData []byte, ports []int) limaConfig {
	cfg := limaConfig{
		Arch:         limaArch(),
		CPUs:         defaultLimaCPUs,
		Memory:       fmt.Sprintf("%dGiB", defaultLimaMemoryGiB),
		Disk:         fmt.Sprintf("%dGiB", defaultLimaDiskGiB),
		ImagePath:    imagePath,
		UserDataPath: UserDataPath,
		Ports:        ports,
	}
	if len(userData) > 0 {
		// A Go quoted string is a valid YAML double-quoted string.
		cfg.UserData = strconv.Quote(string(userData))
	}
	return cfg
}

// Writes the Lima YAML configuration file and returns its path.
//
// The configuration is generated with [buildLimaConfig] and rendered using
// [limaConfigTemplate]. The file is written to disk so it can be read by
// limactl when creating the VM. The file and the Lima home holding it are
// readable only by the user, because Lima keeps copies of the configuration,
// with the user data, in that home. An existing file is replaced. Returns the
// path to the file that was generated.
func (v *VM) generateLimaConfig(imagePath string, userData []byte, ports []int) (string, error) {
	configPath := v.limaConfigPath()
	if err := prepareLimaHome(filepath.Dir(configPath)); err != nil {
		return "", err
	}
	if err := writeLimaConfig(configPath, buildLimaConfig(imagePath, userData, ports)); err != nil {
		return "", err
	}
	return configPath, nil
}

// Creates home, the Lima home, when it is missing, and makes it reachable only
// by the user.
func prepareLimaHome(home string) error {
	if err := os.MkdirAll(home, xos.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descConfigureLima).
			Reason("configuration directory %s could not be created", home).
			Err()
	}
	if err := os.Chmod(home, xos.OwnerDirMode); err != nil {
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
	f, err := xos.CreateAtomic(filepath.Dir(path), xos.OwnerFileMode)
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
