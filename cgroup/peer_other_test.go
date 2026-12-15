//go:build !linux

package cgroup

import (
	"errors"
	"testing"
)

func TestPeerUnsupported(t *testing.T) {
	if _, err := Peer(nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Peer() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
