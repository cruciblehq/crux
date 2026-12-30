package companion

import (
	"net/http"

	"github.com/cruciblehq/crux/crex"
)

// Classification of a failed request.
//
// Carried in the Code field of an [Error] so the worker can branch on the
// type of failure beyond the HTTP status.
type ErrorCode string

// Known error codes.
const (
	ErrorCodeWorkerNotIdentified ErrorCode = "worker_not_identified" // The calling process is not the socket's worker.
	ErrorCodeEndpointNotFound    ErrorCode = "endpoint_not_found"    // The agent serves no such method and path.
	ErrorCodeInvalidRequest      ErrorCode = "invalid_request"       // The request's body is not what the endpoint takes.
	ErrorCodeInternalError       ErrorCode = "internal_error"        // Unexpected failure in the agent.
)

// HTTP status of a response that carries an [Error] with each known code.
var errorCodeStatus = map[ErrorCode]int{
	ErrorCodeWorkerNotIdentified: http.StatusForbidden,
	ErrorCodeEndpointNotFound:    http.StatusNotFound,
	ErrorCodeInvalidRequest:      http.StatusBadRequest,
	ErrorCodeInternalError:       http.StatusInternalServerError,
}

// Checks that the error code is a known value.
//
// Fails with [ErrInvalidErrorCode] when it is not.
func validateErrorCode(code ErrorCode) error {
	if _, ok := errorCodeStatus[code]; !ok {
		return crex.Newf(ErrInvalidErrorCode, "error code %q is not a known worker error code", code)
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
