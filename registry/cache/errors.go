package cache

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrEntryNotFound  = crex.New("entry not found in cache")
	ErrInvalidEntry   = crex.New("invalid cache entry")
	ErrNotExtracted   = crex.New("entry not extracted")
	ErrInvalidArchive = crex.New("invalid archive")
	ErrInvalidDigest  = crex.New("invalid digest")
)
