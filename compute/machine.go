package compute

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/cruciblehq/crux/dirs"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/spec/registry/cache"
	"github.com/cruciblehq/utils-go/crex"
)

// Registry coordinates of the default machine image.
const (
	machineType      = "machine"         // Registry resource type for the machine image.
	machineNamespace = "crucible"        // Registry namespace for the machine image.
	machineName      = "machine-default" // Registry resource name for the machine image.
	machineVersion   = "0.4.0"           // Pinned machine image version.
	machineExtension = ".qcow2"          // Disk image file extension.
)

// Value of [runtime.GOARCH] on 64-bit ARM.
const goarchARM64 = "arm64"

// Architecture names of the disk images in the machine image archive.
const (
	imageArchARM64 = "aarch64" // 64-bit ARM.
	imageArchAMD64 = "x86_64"  // 64-bit x86.
)

// Ensures the default machine disk image is available in the local cache.
//
// Downloads it from reg if it is not cached yet. Returns the local
// filesystem path to the image file.
func EnsureMachineImage(ctx context.Context, reg reference.Registry) (string, error) {
	path, err := cachedMachineImagePath()
	if errors.Is(err, ErrMachineImageNotFound) {
		slog.Info("machine image not in cache, downloading...",
			"namespace", machineNamespace,
			"name", machineName,
			"version", machineVersion,
		)
		if err := fetchMachineImage(ctx, reg); err != nil {
			return "", err
		}
		path, err = cachedMachineImagePath()
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// Downloads and caches the machine disk image from the registry.
//
// Pulls the pinned machine image version and extracts it into the local
// registry cache. After this returns, [cachedMachineImagePath] should resolve.
// The image is built and pushed by the Crucible team. It is an Ubuntu
// cloud image, shipped with the cruxd binaries, that the local provider boots
// the VM from.
func fetchMachineImage(ctx context.Context, reg reference.Registry) error {
	const description = "cannot download machine image"
	if reg.IsZero() {
		return crex.ProgrammingError(description, "the machine image registry is required").
			Err()
	}

	src, err := registry.NewSource(reg, machineNamespace, dirs.Registry(), nil)
	if err != nil {
		return crex.SystemError(description, "the registry source could not be initialized").
			Recovery("Check your network connection and try again.").
			Cause(err).
			Err()
	}

	id, err := reference.NewIdentifier(machineType, reg, machineNamespace, machineName)
	if err != nil {
		return crex.ProgrammingError(description, "the machine image identifier is invalid").
			Cause(err).
			Err()
	}
	ref, err := reference.New(id, machineVersion, nil)
	if err != nil {
		return crex.SystemError(description, "the machine image reference is invalid").
			Recovery("If the problem persists, report it to the Crucible team.").
			Cause(err).
			Err()
	}

	if _, err := src.Pull(ctx, ref); err != nil {
		return crex.SystemError(description, "the machine image could not be retrieved from the registry").
			Recovery("Check your network connection and try again.").
			Cause(err).
			Err()
	}
	return nil
}

// Returns the local path of the cached machine disk image.
//
// Looks in the cache for the pinned machine image version, from any registry.
// If it is not there, returns [ErrMachineImageNotFound]. It's up to the caller
// to decide whether to attempt a fetch from the registry.
func cachedMachineImagePath() (string, error) {
	c, err := cache.Open(dirs.Registry())
	if err != nil {
		return "", err
	}
	defer c.Close()

	id, err := reference.NewIdentifier(machineType, reference.Registry{}, machineNamespace, machineName)
	if err != nil {
		return "", err
	}
	ref, err := reference.New(id, machineVersion, nil)
	if err != nil {
		return "", err
	}
	entries, err := registry.Cached(c, ref)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", crex.Newf(ErrMachineImageNotFound, "%s/%s %s is not in the cache", machineNamespace, machineName, machineVersion)
	}
	dir, err := c.Extract(entries[0].Digest)
	if err != nil {
		return "", err
	}

	path := filepath.Join(dir, fmt.Sprintf("%s%s", machineArch(), machineExtension))
	if _, err := os.Stat(path); err != nil {
		return "", crex.Newf(ErrMachineImageNotFound, "expected at %s", path)
	}
	return path, nil
}

// Returns the architecture name the machine image archive uses for this
// platform (x86_64 or aarch64).
func machineArch() string {
	switch runtime.GOARCH {
	case goarchARM64:
		return imageArchARM64
	default:
		return imageArchAMD64
	}
}
