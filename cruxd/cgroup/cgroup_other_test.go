//go:build !linux

package cgroup

import (
	"errors"
	"os/exec"
	"testing"
)

func TestStartUnsupported(t *testing.T) {
	if err := Start(exec.Command("true"), "/worker"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Start() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
