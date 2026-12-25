package containerd

import "github.com/cruciblehq/crux/crex"

var (
	ErrImport        = crex.New("image import failed")
	ErrMissingImage  = crex.New("missing image")
	ErrContainer     = crex.New("container operation failed")
	ErrBlueprint     = crex.New("blueprint operation failed")
	ErrPull          = crex.New("pull failed")
	ErrInvalidConfig = crex.New("invalid configuration")
	ErrIDExists      = crex.New("user or group ID exists")
)
