package xhttp

import (
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xmime"
)

// Checks that the Content-Type value header names the media type expected.
//
// The header's parameters are ignored (see [xmime.Matches]). Returns
// [ErrUnexpectedContentType] when the media types differ.
func CheckContentType(header, expected string) error {
	if !xmime.Matches(header, expected) {
		return crex.Newf(ErrUnexpectedContentType, "body has media type %q where %q is expected", header, expected)
	}
	return nil
}
