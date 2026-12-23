package blueprint

import "github.com/cruciblehq/crux/crex"

var (
	ErrBuildPlan      = crex.New("blueprint build failed")
	ErrInvalidBuilder = crex.New("invalid blueprint builder")
)
