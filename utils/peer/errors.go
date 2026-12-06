package peer

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrPeerNotFound        = crex.New("peer not found")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
