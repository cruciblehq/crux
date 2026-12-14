//go:build !darwin && !linux

package lima

import (
	"context"
	"io"
)

// Fails because the local provider does not support this platform.
func CreateInstance(_ context.Context, _ string, _ []byte) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func RemoveInstance(_ context.Context) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func StartInstance(_ context.Context) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func StopInstance(_ context.Context) error {
	return ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func ReadInstanceState(_ context.Context) (InstanceState, error) {
	return "", ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func ExecInstance(_ context.Context, _, _ io.Writer, _ string, _ ...string) (int, error) {
	return -1, ErrUnsupportedPlatform
}

// Fails because the local provider does not support this platform.
func ListInstances(_ context.Context) ([]string, error) {
	return nil, ErrUnsupportedPlatform
}

// Returns an empty address because the local provider does not support this platform.
func CruxdAddress() string {
	return ""
}
