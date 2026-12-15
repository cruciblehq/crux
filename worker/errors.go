package worker

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidIdentity  = crex.New("invalid identity")
	ErrInvalidError     = crex.New("invalid error response")
	ErrInvalidErrorCode = crex.New("invalid error code")
)
