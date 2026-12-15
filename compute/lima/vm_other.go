//go:build !darwin && !linux

package lima

import (
	"context"
	"io"
)

// Fails because the local provider does not support this platform.
func (v *VM) CreateInstance(_ context.Context, _ string, _ []byte, _ []int) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func (v *VM) RemoveInstance(_ context.Context) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func (v *VM) StartInstance(_ context.Context) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func (v *VM) StopInstance(_ context.Context) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func (v *VM) ReadInstanceState(_ context.Context) (InstanceState, error) {
	return "", ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func (v *VM) ExecInstance(_ context.Context, _, _ io.Writer, _ string, _ ...string) (int, error) {
	return -1, ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func (v *VM) ListInstances(_ context.Context) ([]string, error) {
	return nil, ErrUnsupportedPlatform
}

// Returns an empty host because the local provider does not support this
// platform.
func Address() string {
	return ""
}
