package netns

import "github.com/cruciblehq/crux/crex"

var (
	ErrUnsupportedPlatform = crex.New("unsupported platform")
	ErrLinkNotFound        = crex.New("link not found")
)
