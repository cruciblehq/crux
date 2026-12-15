package xhttp

import "github.com/cruciblehq/crux/crex"

var (
	ErrUnexpectedContentType = crex.New("unexpected content type")
	ErrInvalidBody           = crex.New("invalid message body")
	ErrInvalidURL            = crex.New("invalid URL")
)
