package resource

import (
	"context"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Holds the output of a successful [Pack] call.
type PackResult struct {
	Output string // Path where the bundle was written.
}

// Packs a built resource into a bundle.
//
// Archives the build directory, which holds the manifest and the build
// artifacts, into output. The compression follows the output extension, which
// must be .tar.zst.
func Pack(_ context.Context, buildDir, output string) (*PackResult, error) {
	if err := ensureOutputDir(output); err != nil {
		return nil, err
	}

	if err := createArchive(output, buildDir); err != nil {
		return nil, err
	}

	return &PackResult{Output: output}, nil
}

// Ensures the output directory exists for the bundle.
func ensureOutputDir(outputPath string) error {
	outputDir := filepath.Dir(outputPath)
	if outputDir == "." || outputDir == "" {
		return nil
	}
	if err := os.MkdirAll(outputDir, xos.DefaultDirMode); err != nil {
		return crex.Wrapf(ErrFileSystemOperation, crex.Explain(err), "directory %s could not be created", outputDir)
	}
	return nil
}

// Creates the archive from the build directory contents.
//
// Archives the build directory unchanged. The manifest and build artifacts are
// assumed to already be in their final form. The compression follows the
// output extension, and the archive appears at outputPath only once it is
// complete.
func createArchive(outputPath, buildDir string) error {
	const description = "failed to create bundle"

	format, err := archive.FormatOfName(outputPath)
	if err != nil {
		return crex.From(err).
			Description(description).
			Recovery("Use an output path that ends in .tar.zst.").
			Err()
	}

	af, err := xos.CreateAtomic(filepath.Dir(outputPath), xos.DefaultFileMode)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Is(ErrFileSystemOperation).
			Description(description).
			Reason("the archive could not be written to %s", outputPath).
			Err()
	}
	defer af.Abort()

	if err := archive.Write(af, buildDir, "", format); err != nil {
		return crex.From(crex.Explain(err)).
			Description(description).
			Err()
	}
	if err := af.Commit(outputPath); err != nil {
		return crex.From(crex.Explain(err)).
			Is(ErrFileSystemOperation).
			Description(description).
			Reason("the archive could not be written to %s", outputPath).
			Err()
	}

	return nil
}
