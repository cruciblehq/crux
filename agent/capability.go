package agent

import "github.com/cruciblehq/crux/crex"

// Linux capability the agent may grant to a container's main process.
//
// The set holds only capabilities that act on what the container can already
// reach, such as its root filesystem's files. Those that act on the instance,
// such as mounting, loading modules, raw network access, or creating devices,
// are not in it, so no request can grant them.
type Capability string

// Capabilities the agent may grant.
const (
	CapabilityAuditWrite     Capability = "CAP_AUDIT_WRITE"      // Write records to the kernel audit log.
	CapabilityChown          Capability = "CAP_CHOWN"            // Change the owner of any file.
	CapabilityDACOverride    Capability = "CAP_DAC_OVERRIDE"     // Ignore the permissions of files.
	CapabilityFowner         Capability = "CAP_FOWNER"           // Act as the owner of any file.
	CapabilityFsetid         Capability = "CAP_FSETID"           // Keep the set user and group ID bits of a changed file.
	CapabilityKill           Capability = "CAP_KILL"             // Signal any process.
	CapabilityNetBindService Capability = "CAP_NET_BIND_SERVICE" // Listen on ports below 1024.
	CapabilitySetfcap        Capability = "CAP_SETFCAP"          // Set the capabilities of files.
	CapabilitySetgid         Capability = "CAP_SETGID"           // Change group IDs.
	CapabilitySetpcap        Capability = "CAP_SETPCAP"          // Change the process's capabilities.
	CapabilitySetuid         Capability = "CAP_SETUID"           // Change user IDs.
	CapabilitySysChroot      Capability = "CAP_SYS_CHROOT"       // Change the root directory.
)

// Returns the capability as its name in the kernel.
func (c Capability) String() string {
	return string(c)
}

// Checks that the agent may grant c.
//
// Fails with [ErrInvalidExecOptions].
func (c Capability) Validate() error {
	switch c {
	case CapabilityAuditWrite, CapabilityChown, CapabilityDACOverride, CapabilityFowner,
		CapabilityFsetid, CapabilityKill, CapabilityNetBindService, CapabilitySetfcap,
		CapabilitySetgid, CapabilitySetpcap, CapabilitySetuid, CapabilitySysChroot:
		return nil
	}
	return crex.Fail(ErrInvalidExecOptions).
		Reason("capability %q is not one the agent grants", c).
		Err()
}
