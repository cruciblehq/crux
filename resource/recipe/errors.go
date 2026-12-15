package recipe

import "github.com/cruciblehq/crux/crex"

var (
	ErrBuild      = crex.New("build failed")
	ErrStepFailed = crex.New("step failed")
)
