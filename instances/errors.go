package instances

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrNotFound      = crex.New("instance record not found")
	ErrInvalidRecord = crex.New("invalid instance record")
)
