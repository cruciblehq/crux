package cgroup

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidCgroup       = crex.New("invalid cgroup")
	ErrPeerNotFound        = crex.New("peer not found")
	ErrUnsupportedPlatform = crex.New("unsupported platform")
)
