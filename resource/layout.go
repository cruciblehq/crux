package resource

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/xos"
)

// Descriptions of failures of a project's manifest.
const (
	descReadManifest  = "failed to read manifest"
	descWriteManifest = "failed to write manifest"
)

// Locations in a resource project.
const (
	buildDirName = "build"          // Build output directory.
	distDirName  = "dist"           // Distributable archive directory.
	bundleFile   = "bundle.tar.zst" // The built resource's bundle.
)

// Returns the build output directory of the project in dir.
//
// Its contents depend on the resource type. Runtimes and services produce an
// OCI image, and blueprints a plan.
func BuildDir(dir string) string {
	return filepath.Join(dir, buildDirName)
}

// Returns the path to the bundle of the project in dir.
func BundlePath(dir string) string {
	return filepath.Join(dir, distDirName, bundleFile)
}

// Reads the manifest in dir.
//
// Fails with [os.ErrNotExist] when dir has no manifest, and
// [manifest.ErrInvalidManifest] when the manifest is malformed.
func ReadManifest(dir string) (*manifest.Manifest, error) {
	f, err := os.Open(filepath.Join(dir, manifest.ManifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, crex.From(err).
			Description(descReadManifest).
			Reason("%s has no %s", dir, manifest.ManifestFile).
			Err()
	}
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descReadManifest).
			Err()
	}
	defer f.Close()
	return manifest.Decode(f)
}

// Validates m and writes it as the manifest in dir, replacing any manifest
// already there.
//
// The file is replaced atomically, so a failed write leaves the old manifest.
func WriteManifest(dir string, m *manifest.Manifest) error {
	if err := m.Validate(); err != nil {
		return err
	}
	a, err := xos.CreateAtomic(dir, xos.DefaultFileMode)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descWriteManifest).
			Err()
	}
	defer a.Abort()
	if err := manifest.Encode(a, m); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descWriteManifest).
			Err()
	}
	if err := a.Commit(filepath.Join(dir, manifest.ManifestFile)); err != nil {
		return crex.From(crex.Explain(err)).
			Description(descWriteManifest).
			Err()
	}
	return nil
}
