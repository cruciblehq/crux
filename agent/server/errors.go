package server

import "github.com/cruciblehq/crux/crex"

var (
	ErrMissingEnrollment  = crex.New("missing enrollment data")
	ErrAlreadyEnrolled    = crex.New("already enrolled")
	ErrInvalidIdentity    = crex.New("invalid identity state")
	ErrInvalidCertificate = crex.New("invalid agent certificate")
)
