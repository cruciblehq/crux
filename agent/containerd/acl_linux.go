//go:build linux

package containerd

import (
	"errors"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/cruciblehq/crux/crex"
)

// Extended attributes that hold a file's access control lists.
var aclXattrs = []string{
	"system.posix_acl_access",  // Who may use the file.
	"system.posix_acl_default", // What a directory gives the entries created in it.
}

// Returns the path, as the container sees it, of the first file below dir
// with an access control list, or an empty path when there is none.
func findACL(dir string) (string, error) {
	var found string
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		has, err := hasACL(path)
		if err != nil || !has {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		found = filepath.Join("/", rel)
		return fs.SkipAll
	})
	if err != nil {
		return "", crex.Wrapf(ErrContainer, crex.Explain(err), "the container's files could not be searched for access control lists")
	}
	return found, nil
}

// Whether the file at path, which is not followed when it is a link, has an
// access control list.
func hasACL(path string) (bool, error) {
	for _, name := range aclXattrs {
		_, err := unix.Lgetxattr(path, name, nil)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) {
			return false, crex.From(crex.Explain(err)).
				Reason("attribute %s of file %s could not be read", name, path).
				Err()
		}
	}
	return false, nil
}
