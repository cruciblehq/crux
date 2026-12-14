package registry

import (
	"fmt"

	"github.com/cruciblehq/crux/utils/crex"
)

// Error response from the registry API.
//
// Classifies the error through the Code field, which programs can branch on,
// and describes it through the Message field. The media type is
// [MediaTypeError].
type Error struct {
	Code      ErrorCode `codec:"code"`       // Error code (see [ErrorCode]).
	Message   string    `codec:"message"`    // Error description.
	RequestID string    `codec:"request_id"` // Identifier of the request in the logs of the registry, or empty.
}

// Implements the error interface.
func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Validates the error response.
//
// The code must be a known [ErrorCode] and the message must not be empty.
func (e *Error) Validate() error {
	if err := validateErrorCode(e.Code); err != nil {
		return crex.Wrap(ErrInvalidError, err)
	}
	if e.Message == "" {
		return crex.Newf(ErrInvalidError, "error with code %q has no message", e.Code)
	}
	return nil
}
