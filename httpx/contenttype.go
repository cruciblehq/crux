package httpx

import (
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/mediatype"
)

// Checks that the Content-Type value header names the media type expected.
//
// Parameters of header are ignored (see [mediatype.Matches]). Returns
// [ErrUnexpectedContentType] when the media types differ.
func CheckContentType(header, expected string) error {
	if !mediatype.Matches(header, expected) {
		return crex.Newf(ErrUnexpectedContentType, "body has media type %q where %q is expected", header, expected)
	}
	return nil
}
