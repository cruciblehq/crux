//go:build !linux

package supervisor

import "syscall"

// Returns no attributes. Companions run only on Linux, so starting one fails
// before the attributes matter.
func companionAttr(_ uint32) *syscall.SysProcAttr {
	return nil
}
