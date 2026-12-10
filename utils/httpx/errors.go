package httpx

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrUnexpectedContentType = crex.New("unexpected content type")
	ErrInvalidBody           = crex.New("invalid message body")
	ErrInvalidURL            = crex.New("invalid URL")
)
