package compute

import (
	"context"
	"errors"
	"testing"

	"github.com/adrg/xdg"

	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/reference"
)

func TestMachineArch(t *testing.T) {
	got := machineArch()
	if got != manifest.MachineArchARM64 && got != manifest.MachineArchAMD64 {
		t.Errorf("machineArch() = %q, want %q or %q", got, manifest.MachineArchARM64, manifest.MachineArchAMD64)
	}
}

func TestCachedMachineImagePath_MissingImage(t *testing.T) {
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	xdg.Reload()

	if _, err := cachedMachineImagePath(); !errors.Is(err, ErrMachineImageNotFound) {
		t.Fatalf("cachedMachineImagePath() error = %v, want ErrMachineImageMissing", err)
	}
}

func TestFetchMachineImage_RequiresRegistry(t *testing.T) {
	if err := fetchMachineImage(context.Background(), reference.Registry{}); err == nil {
		t.Fatal("fetchMachineImage(Registry{}) = nil, want non-nil error")
	}
}
