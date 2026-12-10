package resource

import (
	"debug/buildinfo"

	"github.com/cruciblehq/crux/utils/crex"
)

// Names of the Go build settings that hold version control state.
const (
	settingRevision = "vcs.revision" // Revision the binary was built from.
	settingModified = "vcs.modified" // "true" when the checkout had uncommitted changes.
)

// Returns the git revision the Go binary at path was built from, and whether
// the checkout had uncommitted changes.
//
// The revision is read from the file, so a binary built for another
// architecture can be read too. Fails with an error wrapping
// [ErrInvalidAgentBinary] when path is not a Go binary or holds no revision.
func binaryRevision(path string) (string, bool, error) {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return "", false, crex.Wrapf(ErrInvalidAgentBinary, err, "%s is not a Go binary", path)
	}
	var revision string
	var modified bool
	for _, s := range info.Settings {
		switch s.Key {
		case settingRevision:
			revision = s.Value
		case settingModified:
			modified = s.Value == "true"
		}
	}
	if revision == "" {
		return "", false, crex.Newf(ErrInvalidAgentBinary, "%s holds no revision", path)
	}
	return revision, modified, nil
}
