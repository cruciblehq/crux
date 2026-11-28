package cache

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrNotFound       = crex.New("entry not found in cache")
	ErrDigestMismatch = crex.New("archive digest mismatch")
	ErrInvalidDigest  = crex.New("invalid digest")
)
