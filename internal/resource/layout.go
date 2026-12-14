package resource

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

// Descriptions of failures of the manifest of a project.
const (
	descReadManifest  = "cannot read manifest"
	descWriteManifest = "cannot write manifest"
)

// Locations in a resource project.
const (
	buildDirName = "build"           // Build output directory.
	distDirName  = "dist"            // Distributable archive directory.
	packageFile  = "package.tar.zst" // Packaged resource archive.
)

// Returns the build output directory of the project in dir.
//
// Its contents depend on the resource type. Widgets produce a JavaScript
// bundle, runtimes and services an OCI image, and blueprints a plan.
func BuildDir(dir string) string {
	return filepath.Join(dir, buildDirName)
}

// Returns the path to the packaged archive of the project in dir.
func PackagePath(dir string) string {
	return filepath.Join(dir, distDirName, packageFile)
}

// Reads the manifest in dir.
//
// Returns an error that wraps [os.ErrNotExist] when dir has no manifest, and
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

// Writes m as the manifest in dir, replacing any manifest already there.
//
// The file is replaced atomically, so a failed write leaves the old manifest.
func WriteManifest(dir string, m *manifest.Manifest) error {
	a, err := file.CreateAtomic(dir, file.DefaultFileMode)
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
