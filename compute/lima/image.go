package lima

import (
	"context"
	"os"
	"path/filepath"

	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
)

// Checks that a machine disk image exists and returns its image ID.
//
// The local provider uses the image directly from the local filesystem, so this
// function only checks that the file exists and is accessible. The returned
// path is the image ID passed to [CreateInstance]. Returns
// [ErrMachineImageNotFound] if the file cannot be accessed.
func ImportMachineImage(_ context.Context, path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", crex.SystemError("cannot access machine image", "the machine image file is missing or unreadable").
			Recovery("Download the machine image again and retry.").
			Cause(crex.Wrap(ErrMachineImageNotFound, err)).
			Err()
	}
	return path, nil
}

// Removes the imported machine image id if it lies inside tempDir.
//
// Images outside tempDir belong to the caller and are left in place.
func RemoveMachineImage(_ context.Context, id, tempDir string) error {
	abs, err := filepath.Abs(id)
	if err != nil {
		return err
	}
	prefix, err := filepath.Abs(tempDir)
	if err != nil {
		return err
	}
	if !file.IsInside(abs, prefix) {
		return nil
	}
	return os.Remove(abs)
}
