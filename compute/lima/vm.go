package lima

import (
	"path/filepath"

	"github.com/cruciblehq/crux/crex"
)

// The local instance's Lima VM.
//
// Lima is installed in dir and keeps the VM in home, its LIMA_HOME, rather
// than in ~/.lima.
type VM struct {
	dir  string // The vendored Lima install's directory.
	home string // Lima home holding the VM.
}

// Returns the VM whose Lima install is in dir and whose Lima home is home.
//
// Neither needs to exist. Lima is downloaded into dir, and home is created,
// when the VM is created. Fails with [ErrInvalidDirectory] when dir or home
// is not an absolute path.
func New(dir, home string) (*VM, error) {
	v := &VM{
		dir:  dir,
		home: home,
	}
	if err := v.Validate(); err != nil {
		return nil, err
	}
	return v, nil
}

// Fails with [ErrInvalidDirectory] when the Lima install directory or the
// Lima home is not an absolute path.
func (v *VM) Validate() error {
	if !filepath.IsAbs(v.dir) {
		return crex.Newf(ErrInvalidDirectory, "Lima install directory %q is not an absolute path", v.dir)
	}
	if !filepath.IsAbs(v.home) {
		return crex.Newf(ErrInvalidDirectory, "Lima home %q is not an absolute path", v.home)
	}
	return nil
}
