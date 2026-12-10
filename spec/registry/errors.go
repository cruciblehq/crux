package registry

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrInvalidVersion           = crex.New("invalid version")
	ErrInvalidTimestamp         = crex.New("invalid timestamp")
	ErrInvalidDigest            = crex.New("invalid digest")
	ErrInvalidCount             = crex.New("invalid count")
	ErrInvalidErrorCode         = crex.New("invalid error code")
	ErrInvalidError             = crex.New("invalid error response")
	ErrInvalidNamespace         = crex.New("invalid namespace")
	ErrInvalidResource          = crex.New("invalid resource")
	ErrInvalidRelease           = crex.New("invalid release")
	ErrInvalidPage              = crex.New("invalid page")
	ErrInvalidIdentifier        = crex.New("invalid resource identifier")
	ErrMissingRegistry          = crex.New("registry is required")
	ErrMissingClient            = crex.New("registry client is required")
	ErrMissingNamespace         = crex.New("default namespace is required")
	ErrMissingCache             = crex.New("cache directory is required")
	ErrUnsupportedLocalResource = crex.New("local resources are not supported")
	ErrNamespaceNotFound        = crex.New("namespace not found")
	ErrReleaseNotFound          = crex.New("release not found")
	ErrReleaseExists            = crex.New("release already exists")
	ErrReleaseSuperseded        = crex.New("a public release with the same major and minor has a higher version")
)
