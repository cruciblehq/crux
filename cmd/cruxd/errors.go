package main

import "github.com/cruciblehq/crux/crex"

var (
	errInvalidPort   = crex.New("invalid port")
	errInvalidSocket = crex.New("invalid socket")
)
