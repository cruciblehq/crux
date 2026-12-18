package containerd

import "github.com/cruciblehq/crux/crex"

var (
	ErrImport        = crex.New("image import failed")
	ErrMissingImage  = crex.New("missing image")
	ErrContainer     = crex.New("container operation failed")
	ErrInvalidUserID = crex.New("invalid user or group ID")
	ErrBlueprint     = crex.New("blueprint operation failed")
	ErrPull          = crex.New("pull failed")
	ErrInvalidConfig = crex.New("invalid config")
	ErrIDExists      = crex.New("user or group ID exists")
)
