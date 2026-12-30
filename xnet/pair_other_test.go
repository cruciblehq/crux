//go:build !linux

package xnet

import (
	"errors"
	"testing"
)

func TestPairUnsupported(t *testing.T) {
	if _, _, err := Pair(SocketSeqpacket); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Pair() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
