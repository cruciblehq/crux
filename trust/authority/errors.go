package authority

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidState        = crex.New("invalid certificate authority state")
	ErrInstanceNotEnrolled = crex.New("instance not enrolled")
	ErrRecordNotFound      = crex.New("instance record not found")
	ErrRecordExists        = crex.New("instance record exists")
	ErrInvalidRecord       = crex.New("invalid instance record")
)
