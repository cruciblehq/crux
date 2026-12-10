package workload

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrInvalidAssignment   = crex.New("invalid assignment")
	ErrInvalidChannel      = crex.New("invalid channel")
	ErrInvalidMessage      = crex.New("invalid message")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
