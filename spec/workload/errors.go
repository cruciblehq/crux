package workload

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrInvalidIdentity  = crex.New("invalid identity")
	ErrInvalidError     = crex.New("invalid error response")
	ErrInvalidErrorCode = crex.New("invalid error code")
)
