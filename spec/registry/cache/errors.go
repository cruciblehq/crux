package cache

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrEntryNotFound  = crex.New("entry not found in cache")
	ErrNotExtracted   = crex.New("entry not extracted")
	ErrInvalidArchive = crex.New("invalid archive")
	ErrInvalidDigest  = crex.New("invalid digest")
)
