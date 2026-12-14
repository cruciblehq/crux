package cgroup

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidCgroup       = crex.New("invalid cgroup")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
