package lima

import (
	"context"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Checks that a machine disk image exists and returns its image ID.
//
// The local provider uses the image directly from the local filesystem, so this
// function only checks that the file exists and is accessible. The returned
// path is the image ID passed to [CreateInstance]. Returns
// [ErrMachineImageNotFound] if the file cannot be accessed.
func ImportMachineImage(_ context.Context, path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", crex.From(crex.Explain(err)).
			Is(ErrMachineImageNotFound).
			Description("failed to access machine image").
			Reason("machine image file %s is missing or unreadable", path).
			Err()
	}
	return path, nil
}

// Deletes the imported machine image id if it lies inside tempDir.
//
// Images outside tempDir belong to the caller and are left in place.
func DeleteMachineImage(_ context.Context, id, tempDir string) error {
	abs, err := filepath.Abs(id)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the absolute path of machine image %s could not be found", id).
			Err()
	}
	prefix, err := filepath.Abs(tempDir)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the absolute path of directory %s could not be found", tempDir).
			Err()
	}
	if !xos.IsInside(abs, prefix) {
		return nil
	}
	if err := os.Remove(abs); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("machine image file %s could not be removed", abs).
			Err()
	}
	return nil
}
