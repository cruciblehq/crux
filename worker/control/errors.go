package control

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidAssignment   = crex.New("invalid assignment")
	ErrInvalidConn         = crex.New("invalid control connection")
	ErrInvalidJournal      = crex.New("invalid journal socket")
	ErrInvalidMessage      = crex.New("invalid message")
	ErrInvalidReport       = crex.New("invalid report")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
