package workload

import (
	"net/http"

	"github.com/cruciblehq/utils-go/crex"
)

// Classification of a failed request.
//
// Carried in the Code field of an [Error] so the worker can branch on the
// type of failure beyond the HTTP status.
type ErrorCode string

// Known error codes.
const (
	ErrorCodeWorkerNotIdentified ErrorCode = "worker_not_identified" // The calling process is not the worker of the socket.
	ErrorCodeEndpointNotFound    ErrorCode = "endpoint_not_found"    // The agent serves no such method and path.
	ErrorCodeTooManyRequests     ErrorCode = "too_many_requests"     // The worker has too many requests in progress.
	ErrorCodeInternalError       ErrorCode = "internal_error"        // Unexpected failure in the agent.
)

// HTTP status of a response that carries an [Error] with each known code.
var errorCodeStatus = map[ErrorCode]int{
	ErrorCodeWorkerNotIdentified: http.StatusForbidden,
	ErrorCodeEndpointNotFound:    http.StatusNotFound,
	ErrorCodeTooManyRequests:     http.StatusTooManyRequests,
	ErrorCodeInternalError:       http.StatusInternalServerError,
}

// Checks that the error code is a known value.
//
// Returns an error wrapping [ErrInvalidErrorCode] when it is not.
func validateErrorCode(code ErrorCode) error {
	if _, ok := errorCodeStatus[code]; !ok {
		return crex.Newf(ErrInvalidErrorCode, "error code %q is not a known workload error code", code)
	}
	return nil
}

// Returns the HTTP status of a response that carries an [Error] with the code.
//
// Unknown codes map to 500.
func (c ErrorCode) HTTPStatus() int {
	if status, ok := errorCodeStatus[c]; ok {
		return status
	}
	return http.StatusInternalServerError
}
