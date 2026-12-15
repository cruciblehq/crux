//go:build !linux

package supervisor

import "syscall"

// Returns no attributes. Servers run only on Linux, so starting one fails
// before the attributes matter.
func serverAttr(_ uint32) *syscall.SysProcAttr {
	return nil
}
