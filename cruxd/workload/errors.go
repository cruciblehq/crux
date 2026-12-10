package workload

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrInvalidAssignment   = crex.New("invalid assignment")
	ErrInvalidChannel      = crex.New("invalid channel")
	ErrInvalidMessage      = crex.New("invalid message")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
