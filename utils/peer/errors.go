package peer

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrPeerNotFound        = crex.New("peer not found")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
