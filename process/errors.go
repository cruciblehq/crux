package process

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrStart = crex.New("command could not start")
	ErrExit  = crex.New("command failed")
)
