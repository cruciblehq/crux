package agent

import (
	"net/http"

	"github.com/cruciblehq/crux/crex"
)

// Classification of a failed operation.
//
// Carried in the Code field of an [Error] so the client can branch on the type
// of failure beyond the HTTP status.
type ErrorCode string

// Known error codes.
const (
	ErrorCodeBadRequest               ErrorCode = "bad_request"                // Malformed or invalid request.
	ErrorCodeLeaseNotFound            ErrorCode = "lease_not_found"            // The instance has no such lease.
	ErrorCodeImageNotFound            ErrorCode = "image_not_found"            // The agent's store has no such image.
	ErrorCodePathNotFound             ErrorCode = "path_not_found"             // No layer of the image holds the path.
	ErrorCodeContainerNotFound        ErrorCode = "container_not_found"        // The instance has no such container.
	ErrorCodeContainerRunning         ErrorCode = "container_running"          // The container is running.
	ErrorCodeContainerNotRunning      ErrorCode = "container_not_running"      // The container is not running.
	ErrorCodeBlueprintNotFound        ErrorCode = "blueprint_not_found"        // The instance has no such blueprint.
	ErrorCodeBlueprintExists          ErrorCode = "blueprint_exists"           // The instance has the blueprint already.
	ErrorCodeBlueprintRunning         ErrorCode = "blueprint_running"          // The blueprint is running.
	ErrorCodeBlueprintNotRunning      ErrorCode = "blueprint_not_running"      // The blueprint is not running.
	ErrorCodeUnsupportedLocalResource ErrorCode = "unsupported_local_resource" // The agent does not accept local resources.
	ErrorCodeUnsupportedFile          ErrorCode = "unsupported_file"           // A file in the container cannot be stored in an image.
	ErrorCodeInvalidDigest            ErrorCode = "invalid_digest"             // An archive does not have the digest its reference names.
	ErrorCodeAgentNotEnrolled         ErrorCode = "agent_not_enrolled"         // The agent serves only enrollment until it is enrolled.
	ErrorCodeAgentEnrolled            ErrorCode = "agent_enrolled"             // The agent is enrolled and refuses enrollment.
	ErrorCodeEndpointNotFound         ErrorCode = "endpoint_not_found"         // The agent serves no such method and path.
	ErrorCodeUnavailable              ErrorCode = "unavailable"                // A service the agent depends on cannot serve requests.
	ErrorCodeInternalError            ErrorCode = "internal_error"             // Unexpected failure in the agent.
)

// HTTP status of a response that carries an [Error] with each known code.
var errorCodeStatus = map[ErrorCode]int{
	ErrorCodeBadRequest:               http.StatusBadRequest,
	ErrorCodeLeaseNotFound:            http.StatusNotFound,
	ErrorCodeImageNotFound:            http.StatusNotFound,
	ErrorCodePathNotFound:             http.StatusNotFound,
	ErrorCodeContainerNotFound:        http.StatusNotFound,
	ErrorCodeContainerRunning:         http.StatusConflict,
	ErrorCodeContainerNotRunning:      http.StatusConflict,
	ErrorCodeBlueprintNotFound:        http.StatusNotFound,
	ErrorCodeBlueprintExists:          http.StatusConflict,
	ErrorCodeBlueprintRunning:         http.StatusConflict,
	ErrorCodeBlueprintNotRunning:      http.StatusConflict,
	ErrorCodeUnsupportedLocalResource: http.StatusForbidden,
	ErrorCodeUnsupportedFile:          http.StatusUnprocessableEntity,
	ErrorCodeInvalidDigest:            http.StatusConflict,
	ErrorCodeAgentNotEnrolled:         http.StatusForbidden,
	ErrorCodeAgentEnrolled:            http.StatusConflict,
	ErrorCodeEndpointNotFound:         http.StatusNotFound,
	ErrorCodeUnavailable:              http.StatusServiceUnavailable,
	ErrorCodeInternalError:            http.StatusInternalServerError,
}

// Checks that the error code is a known value.
//
// Fails with [ErrInvalidErrorCode] when it is not.
func validateErrorCode(code ErrorCode) error {
	if _, ok := errorCodeStatus[code]; !ok {
		return crex.Newf(ErrInvalidErrorCode, "error code %q is not a known agent error code", code)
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

// Whether the code refuses the request, rather than report a failure of the
// agent.
func (c ErrorCode) Refusal() bool {
	return c != ErrorCodeInternalError && c != ErrorCodeUnavailable
}
