package control

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidAssignment   = crex.New("invalid assignment")
	ErrInvalidControl      = crex.New("invalid control connection")
	ErrInvalidMessage      = crex.New("invalid message")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
