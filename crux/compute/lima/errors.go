package lima

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrUnsupportedPlatform  = crex.New("the local provider supports only macOS and Linux")
	ErrInstanceNotFound     = crex.New("instance not found")
	ErrInstanceExists       = crex.New("instance exists")
	ErrInstanceStarted      = crex.New("instance started")
	ErrInstanceNotStarted   = crex.New("instance not started")
	ErrMachineImageNotFound = crex.New("machine image not found")
)
