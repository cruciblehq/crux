package instances

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrRecordNotFound = crex.New("instance record not found")
	ErrRecordExists   = crex.New("instance record exists")
	ErrInvalidRecord  = crex.New("invalid instance record")
)
