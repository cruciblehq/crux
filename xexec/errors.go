package xexec

import "github.com/cruciblehq/crux/crex"

var (
	ErrStart = crex.New("command could not start")
	ErrExit  = crex.New("command failed")
)
