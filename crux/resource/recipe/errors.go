package recipe

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrBuild      = crex.New("build failed")
	ErrStepFailed = crex.New("step failed")
)
