package workload

import (
	"fmt"

	"github.com/cruciblehq/crux/utils/crex"
)

// Error response for a failed request.
//
// Returned with [MediaTypeError] and the status given by
// [ErrorCode.HTTPStatus]. Code classifies the failure and Message describes it.
type Error struct {
	Code    ErrorCode `codec:"code"`    // Classification that programs can branch on.
	Message string    `codec:"message"` // Description of the failure.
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
