package compute

import "github.com/cruciblehq/crux/crex"

var (
	ErrUnsupportedProvider  = crex.New("unsupported provider")
	ErrInvalidDirectory     = crex.New("invalid directory")
	ErrInvalidInstanceInfo  = crex.New("invalid instance info")
	ErrMachineImageNotFound = crex.New("machine image not found")
	ErrInstanceNotFound     = crex.New("instance not found")
	ErrInstanceExists       = crex.New("instance exists")
	ErrInstanceStarted      = crex.New("instance started")
	ErrInstanceNotStarted   = crex.New("instance not started")
)
