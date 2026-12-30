//go:build linux

package main

import "github.com/cruciblehq/crux/crex"

var (
	errPrivileged          = crex.New("cruxw holds privileges")
	errUnsupportedLandlock = crex.New("unsupported landlock")
)
