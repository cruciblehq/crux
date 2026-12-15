//go:build !linux

package control

import (
	"errors"
	"testing"
)

func TestPairUnsupported(t *testing.T) {
	if _, _, err := Pair(); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Pair() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
