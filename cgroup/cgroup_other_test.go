//go:build !linux

package cgroup

import (
	"context"
	"errors"
	"os/exec"
	"testing"
)

func TestCreateUnsupported(t *testing.T) {
	if err := Create("/worker"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Create() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}

func TestRemoveUnsupported(t *testing.T) {
	if err := Remove("/worker"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Remove() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}

func TestStartUnsupported(t *testing.T) {
	if err := Start(exec.Command("true"), "/worker"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Start() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}

func TestKillUnsupported(t *testing.T) {
	if err := Kill(context.Background(), "/worker"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Errorf("Kill() = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
