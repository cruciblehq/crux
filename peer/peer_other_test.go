//go:build !linux

package peer

import (
	"errors"
	"testing"
)

func TestCgroup_Unsupported(t *testing.T) {
	if _, err := Cgroup(nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Cgroup() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
