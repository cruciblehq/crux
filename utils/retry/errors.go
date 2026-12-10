package retry

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrTimeout         = crex.New("operation did not succeed in time")
	ErrInvalidStrategy = crex.New("invalid retry strategy")
)
