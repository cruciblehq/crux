package lima

import (
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
)

// The Lima VM of the local instance.
//
// Lima is installed in dir and keeps the VM in home, its LIMA_HOME, rather
// than in ~/.lima.
type VM struct {
	dir  string // Directory of the vendored Lima install.
	home string // Lima home holding the VM.
}

// Returns the VM whose Lima install is in dir and whose Lima home is home.
//
// Both must be absolute paths. Neither needs to exist: Lima is downloaded
// into dir, and home is created, when the VM is created. Fails with
// [ErrInvalidDirectory] when a path is not absolute.
func New(dir, home string) (*VM, error) {
	if !filepath.IsAbs(dir) {
		return nil, crex.Newf(ErrInvalidDirectory, "the Lima install directory %q is not an absolute path", dir)
	}
	if !filepath.IsAbs(home) {
		return nil, crex.Newf(ErrInvalidDirectory, "the Lima home %q is not an absolute path", home)
	}
	return &VM{
		dir:  dir,
		home: home,
	}, nil
}
