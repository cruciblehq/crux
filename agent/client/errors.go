package client

import "github.com/cruciblehq/crux/crex"

var (
	ErrCruxd                   = crex.New("cruxd request failed")
	ErrUnsupportedAgentVersion = crex.New("unsupported cruxd protocol version")
)
