package xnet

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidMessage      = crex.New("invalid message")
	ErrInvalidSocket       = crex.New("invalid socket")
	ErrInvalidSocketType   = crex.New("invalid socket type")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
