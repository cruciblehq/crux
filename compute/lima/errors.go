package lima

import "github.com/cruciblehq/crux/crex"

var (
	ErrUnsupportedPlatform  = crex.New("the local provider supports only macOS and Linux")
	ErrInstanceNotFound     = crex.New("instance not found")
	ErrInstanceExists       = crex.New("instance exists")
	ErrInstanceRunning      = crex.New("instance running")
	ErrInstanceNotRunning   = crex.New("instance not running")
	ErrMachineImageNotFound = crex.New("machine image not found")
	ErrInvalidUserData      = crex.New("invalid user data")
	ErrInvalidDirectory     = crex.New("invalid directory")
)
