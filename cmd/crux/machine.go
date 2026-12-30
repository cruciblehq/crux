package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/registry/cache"
)

// Registry coordinates of the default machine image.
const (
	machineType      = "machine"         // Registry resource type for the machine image.
	machineNamespace = "crucible"        // Registry namespace for the machine image.
	machineName      = "machine-default" // Registry resource name for the machine image.
	machineVersion   = "0.8.0"           // Pinned machine image version.
)

// Value of [runtime.GOARCH] on 64-bit ARM.
const goarchARM64 = "arm64"

// Reason of a failure to build the pinned machine image's reference from its
// constants.
const reasonMachineReference = "the machine image reference is not valid"

// Ensures the default machine disk image is available in the local cache.
//
// Downloads it from reg if it is not cached yet. Returns the local
// filesystem path to the image file.
func ensureMachineImage(ctx context.Context, reg reference.Registry) (string, error) {
	path, err := cachedMachineImagePath()
	if errors.Is(err, errMachineImageNotFound) {
		slog.InfoContext(ctx, "machine image not in cache, downloading...",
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
// Pulls the pinned machine image version and extracts it into the local registry
// cache. After this returns, [cachedMachineImagePath] should resolve. The image
// is built and pushed by the Crucible team. It is an Ubuntu cloud image with
// cruxd, cruxw, and containerd installed, which instances boot from.
func fetchMachineImage(ctx context.Context, reg reference.Registry) error {
	const description = "failed to download machine image"
	if reg.IsZero() {
		return crex.Fail(nil).
			Description(description).
			Reason("no registry was given").
			Blame(crex.BlameDeveloper).
			Err()
	}
	src, err := registry.NewSource(reg, machineNamespace, registryDir(), nil)
	if err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}
	ref, err := machineReference(reg)
	if err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}
	if _, err := src.Pull(ctx, ref); err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}
	return nil
}

// Returns the cached machine disk image's local path.
//
// Looks in the cache for the pinned machine image version, from any registry.
// If it is not there, returns [errMachineImageNotFound]. It's up to the caller
// to decide whether to attempt a fetch from the registry.
func cachedMachineImagePath() (string, error) {
	c, err := cache.Open(registryDir())
	if err != nil {
		return "", err
	}
	defer c.Close()

	ref, err := machineReference(reference.Registry{})
	if err != nil {
		return "", err
	}
	entries, err := registry.Cached(c, ref)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", crex.Newf(errMachineImageNotFound, "%s/%s %s is not in the cache", machineNamespace, machineName, machineVersion)
	}
	dir, err := c.Extract(entries[0].Digest)
	if err != nil {
		return "", err
	}

	path := filepath.Join(dir, manifest.MachineDiskFile(machineArch()))
	if _, err := os.Stat(path); err != nil {
		return "", crex.Newf(errMachineImageNotFound, "expected at %s", path)
	}
	return path, nil
}

// Returns the reference of the pinned machine image in reg, or in any
// registry when reg is zero.
//
// The parts of the reference are constants, so a reference that cannot be
// built is a defect.
func machineReference(reg reference.Registry) (*reference.Reference, error) {
	version, err := reference.ParseVersion(machineVersion)
	if err != nil {
		return nil, crex.From(err).
			Reason("the machine image version is not valid").
			Blame(crex.BlameDeveloper).
			Err()
	}
	id, err := reference.NewIdentifier(machineType, reg, machineNamespace, machineName)
	if err != nil {
		return nil, crex.From(err).
			Reason(reasonMachineReference).
			Blame(crex.BlameDeveloper).
			Err()
	}
	ref, err := reference.New(id, version.Constraint(), nil)
	if err != nil {
		return nil, crex.From(err).
			Reason(reasonMachineReference).
			Blame(crex.BlameDeveloper).
			Err()
	}
	return ref, nil
}

// Returns this platform's machine architecture.
func machineArch() manifest.MachineArch {
	switch runtime.GOARCH {
	case goarchARM64:
		return manifest.MachineArchARM64
	default:
		return manifest.MachineArchAMD64
	}
}
