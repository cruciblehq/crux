package compute

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrUnsupportedProvider     = crex.New("unsupported provider")
	ErrCruxd                   = crex.New("cruxd request failed")
	ErrUnsupportedAgentVersion = crex.New("unsupported cruxd protocol version")
	ErrInstanceNotEnrolled     = crex.New("instance not enrolled")
	ErrMachineImageNotFound    = crex.New("machine image not found")
	ErrInstanceNotFound        = crex.New("instance not found")
	ErrInstanceExists          = crex.New("instance exists")
	ErrInstanceStarted         = crex.New("instance started")
	ErrInstanceNotStarted      = crex.New("instance not started")
)
