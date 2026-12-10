package agent

import (
	"fmt"

	"github.com/cruciblehq/crux/utils/crex"
)

// Error response for a failed operation.
//
// Returned with [MediaTypeError] and the status given by [ErrorCode.HTTPStatus]
// when a unary operation cannot complete. Code classifies the failure and
// Message describes it. A failure of a streaming operation during the stream
// is reported instead by a terminal [ExecError] message, because the response
// status is already sent once streaming has begun.
type Error struct {
	Code      ErrorCode `codec:"code"`       // Classification that programs can branch on.
	Message   string    `codec:"message"`    // Description for people.
	RequestID string    `codec:"request_id"` // Identifier of the request in the logs of the agent, or empty.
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
