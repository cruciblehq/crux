//go:build !linux

package control

import (
	"errors"
	"testing"
)

func TestControlPairUnsupported(t *testing.T) {
	if _, _, err := ControlPair(); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("ControlPair() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
