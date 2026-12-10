package reference

import (
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/cruciblehq/crux/utils/crex"
)

// Scheme of a location that names a local package archive.
const fileScheme = "file"

// Whether tok is a file URL, naming a local package archive.
func isFileLocation(tok string) bool {
	return strings.HasPrefix(strings.ToLower(tok), fmt.Sprintf("%s:", fileScheme))
}

// Parses the file URL s into the path of the local file it names.
//
// An absolute path is written "file:///api.tar.zst" or "file:/api.tar.zst",
// and a relative one "file:api.tar.zst". Characters such as spaces are
// percent encoded. The URL must not name a host, or have credentials, a
// query, or a fragment.
func parseFileLocation(s string) (string, error) {
	u, err := url.Parse(s)
	switch {
	case err != nil:
		return "", crex.Newf(ErrInvalidFileLocation, "file location %q is not a file URL", s)
	case u.Host != "" || u.User != nil:
		return "", crex.Newf(ErrInvalidFileLocation, "file location %q must not name a host", s)
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return "", crex.Newf(ErrInvalidFileLocation, "file location %q must not have a query or a fragment", s)
	}
	file := u.Path
	if u.Opaque != "" {
		if file, err = url.PathUnescape(u.Opaque); err != nil {
			return "", crex.Newf(ErrInvalidFileLocation, "file location %q is not a file URL", s)
		}
	}
	if file == "" {
		return "", crex.Newf(ErrInvalidFileLocation, "file location %q has no path", s)
	}
	return file, nil
}

// Returns the file URL of file, which [parseFileLocation] parses back to file.
func fileLocationURL(file string) string {
	escaped := (&url.URL{Path: file}).EscapedPath()
	if path.IsAbs(file) {
		return fmt.Sprintf("%s://%s", fileScheme, escaped)
	}
	return fmt.Sprintf("%s:%s", fileScheme, escaped)
}
