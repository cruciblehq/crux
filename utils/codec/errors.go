package codec

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrUnsupportedFormat = crex.New("unsupported codec format")
	ErrInvalidBase64     = crex.New("invalid base64 data")
)
