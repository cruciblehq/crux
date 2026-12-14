package archive

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/file"
)

// Validates and joins an archive path with the destination directory.
//
// Strips leading "./" prefixes common in tar archives, then uses
// [filepath.Localize] to convert slash-separated paths to OS format and
// [filepath.IsLocal] to ensure the path is local (not absolute, no ".."
// traversal, no reserved names on Windows). Returns the validated path
// joined with dest, or ("", nil) for root entries like "./" that resolve
// to the destination itself.
func validateAndJoinPath(dest, name string) (string, error) {
	name = strings.TrimPrefix(name, "./")
	name = strings.TrimRight(name, "/")

	if name == "." || name == "" {
		return "", nil
	}

	localName, err := filepath.Localize(name)
	if err != nil {
		return "", crex.Wrapf(ErrInvalidPath, err, "path %q is not a valid local path", name)
	}
	if !filepath.IsLocal(localName) {
		return "", crex.Newf(ErrInvalidPath, "path %q leads outside the destination", name)
	}

	return filepath.Join(dest, localName), nil
}

// Rejects symlinks whose resolved target escapes the destination tree.
//
// A relative linkname is resolved from the directory that holds the symlink.
// An absolute linkname is used as is. For example, a symlink at "foo/bar/link"
// with linkname "../x" resolves to "foo/x". It is valid when dest is "foo",
// but invalid when dest is "foo/bar". The resolved link target must be equal
// to or inside the cleaned destination path.
func validateSymlink(dest, target, linkname string) error {
	resolved := linkname
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(target), resolved)
	}
	resolved = filepath.Clean(resolved)
	cleanDest := filepath.Clean(dest)
	if resolved != cleanDest && !file.IsInside(resolved, cleanDest) {
		return crex.Newf(ErrInvalidPath, "symlink target %q leads outside the destination", linkname)
	}
	return nil
}

// Rejects hard links whose target would escape the destination tree.
//
// Hard link Linkname in a tar archive is an archive-relative path to a
// previously extracted entry. It is validated and joined with dest the
// same way regular entry names are, and the directories on the way to it
// are checked as the directories of an entry are, so a symlink already in
// dest cannot lead the link to a file outside it.
func validateHardlink(dest, linkname string) (string, error) {
	target, err := validateAndJoinPath(dest, linkname)
	if err != nil {
		return "", err
	}
	if target == "" {
		return "", crex.Newf(ErrInvalidPath, "hard link target %q is the destination itself", linkname)
	}
	if err := validatePathComponents(dest, filepath.Dir(target)); err != nil {
		return "", err
	}
	return target, nil
}

// Validates each component of the path for directory escape.
//
// Each component of the path is checked for existence and if it is a symlink,
// the resolved target is validated to ensure it does not escape the destination
// tree. This prevents directory traversal attacks via symlinks in intermediate
// directories.
func validatePathComponents(dest, dir string) error {
	cleanDest := filepath.Clean(dest)
	rel, err := filepath.Rel(cleanDest, dir)
	if err != nil {
		return crex.Wrapf(ErrInvalidPath, err, "directory %q is not inside the destination", dir)
	}

	current := cleanDest
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		exists, err := checkComponent(current, cleanDest)
		if err != nil {
			return err
		}
		if !exists {
			return nil
		}
	}
	return nil
}

// Checks current, a component of a path inside cleanDest: a symlink must
// resolve inside cleanDest. Returns false when current does not exist, so
// nothing below it exists either.
func checkComponent(current, cleanDest string) (bool, error) {
	info, err := os.Lstat(current)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, crex.Explain(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true, checkSymlinkEscape(current, cleanDest)
	}
	return true, nil
}

// Rejects symlinks that escape the destination tree.
//
// Unlike [validateSymlink], which validates the declared linkname string, this
// function follows the full OS symlink chain. It is used to detect cases where
// previously extracted or pre-existing symlinks in intermediate path components
// chain together to escape the destination tree.
func checkSymlinkEscape(current, cleanDest string) error {
	resolved, err := filepath.EvalSymlinks(current)
	if err != nil {
		return crex.Wrapf(ErrInvalidPath, err, "symlink %q in the path does not resolve", current)
	}
	resolved = filepath.Clean(resolved)
	if resolved != cleanDest && !file.IsInside(resolved, cleanDest) {
		return crex.Newf(ErrInvalidPath, "symlink %q in the path leads outside the destination", current)
	}
	return nil
}
