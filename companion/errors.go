package companion

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidWorkerIdentity  = crex.New("invalid worker identity")
	ErrInvalidWorkerReadiness = crex.New("invalid worker readiness state")
	ErrInvalidError           = crex.New("invalid error response")
	ErrInvalidErrorCode       = crex.New("invalid error code")
)
