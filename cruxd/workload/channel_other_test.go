//go:build !linux

package workload

import (
	"errors"
	"testing"
)

func TestChannelPairUnsupported(t *testing.T) {
	if _, _, err := channelPair(); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("channelPair() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
