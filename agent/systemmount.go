package agent

import "github.com/cruciblehq/crux/crex"

// Filesystem of the system the agent may mount into a container.
//
// A container's baseline mounts only a read only /proc, which the runtime
// needs. Each value is a mount the agent defines, so no request can name a
// path of the instance.
type SystemMount string

// System mounts the agent may grant.
const (
	SystemMountDev    SystemMount = "dev"    // An empty /dev in memory, which holds the devices the runtime creates.
	SystemMountDevpts SystemMount = "devpts" // The container's terminals at /dev/pts.
	SystemMountShm    SystemMount = "shm"    // Shared memory at /dev/shm.
)

// Returns the mount as its name.
func (m SystemMount) String() string {
	return string(m)
}

// Checks that the agent may grant m.
//
// Fails with [ErrInvalidExecOptions].
func (m SystemMount) Validate() error {
	switch m {
	case SystemMountDev, SystemMountDevpts, SystemMountShm:
		return nil
	}
	return crex.Fail(ErrInvalidExecOptions).
		Reason("system mount %q is not one the agent grants", m).
		Err()
}
