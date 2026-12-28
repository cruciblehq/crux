package worker

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidIdentity  = crex.New("invalid identity")
	ErrInvalidReadiness = crex.New("invalid readiness state")
	ErrInvalidError     = crex.New("invalid error response")
	ErrInvalidErrorCode = crex.New("invalid error code")
)
