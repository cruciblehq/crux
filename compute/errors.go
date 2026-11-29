package compute

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrUnknownProvider            = crex.New("unknown provider")
	ErrCruxd                      = crex.New("cruxd request failed")
	ErrIncompatibleCruxd          = crex.New("incompatible cruxd protocol version")
	ErrNotEnrolled                = crex.New("instance not enrolled")
	ErrMachineImageMissing        = crex.New("machine image not in cache")
	ErrInstanceNotProvisioned     = crex.New("instance has not been provisioned")
	ErrInstanceAlreadyProvisioned = crex.New("instance is already provisioned")
	ErrInstanceNotRunning         = crex.New("instance is not running")
)
