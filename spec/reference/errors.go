package reference

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrInvalidIdentifier        = crex.New("invalid identifier")
	ErrMissingIdentifier        = crex.New("missing identifier")
	ErrInvalidType              = crex.New("invalid resource type")
	ErrInvalidReference         = crex.New("invalid reference")
	ErrInvalidVersion           = crex.New("invalid version")
	ErrInvalidVersionConstraint = crex.New("invalid version constraint")
	ErrMissingVersionConstraint = crex.New("missing version constraint")
	ErrInvalidDigest            = crex.New("invalid digest")
	ErrInvalidRegistry          = crex.New("invalid registry")
	ErrInvalidNamespace         = crex.New("invalid namespace")
	ErrInvalidName              = crex.New("invalid name")
	ErrInvalidFileLocation      = crex.New("invalid file location")
)
