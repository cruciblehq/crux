package client

import "github.com/cruciblehq/crux/crex"

var (
	ErrAgent                   = crex.New("agent request failed")
	ErrUnsupportedAgentVersion = crex.New("unsupported agent protocol version")
)
