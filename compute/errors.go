package compute

import "github.com/cruciblehq/crux/crex"

var (
	ErrUnsupportedProvider  = crex.New("unsupported provider")
	ErrInvalidDirectory     = crex.New("invalid directory")
	ErrInvalidInstanceInfo  = crex.New("invalid instance information")
	ErrMachineImageNotFound = crex.New("machine image not found")
	ErrInstanceNotFound     = crex.New("instance not found")
	ErrInstanceExists       = crex.New("instance exists")
	ErrInstanceRunning      = crex.New("instance running")
	ErrInstanceNotRunning   = crex.New("instance not running")
)
