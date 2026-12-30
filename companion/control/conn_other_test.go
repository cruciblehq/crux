//go:build !linux

package control

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/xnet"
)

func TestPairUnsupported(t *testing.T) {
	if _, _, err := Pair(); !errors.Is(err, xnet.ErrUnsupportedPlatform) {
		t.Errorf("Pair() = %v, want %v", err, xnet.ErrUnsupportedPlatform)
	}
}
