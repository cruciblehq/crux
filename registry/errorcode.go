package registry

import (
	"net/http"

	"github.com/cruciblehq/crux/utils/crex"
)

// Classification of a registry error.
//
// Provides granular error information beyond HTTP status codes, enabling
// clients to implement specific error handling logic. Used in the Code field
// of [Error] responses.
type ErrorCode string

// Known error codes.
const (
	ErrorCodeBadRequest        ErrorCode = "bad_request"         // Request validation failed (malformed body, invalid fields).
	ErrorCodeUnauthorized      ErrorCode = "unauthorized"        // Request has no valid credential.
	ErrorCodeNotFound          ErrorCode = "not_found"           // Requested namespace, resource, or release does not exist.
	ErrorCodeNamespaceExists   ErrorCode = "namespace_exists"    // Cannot create namespace: name already in use.
	ErrorCodeNamespaceNotEmpty ErrorCode = "namespace_not_empty" // Cannot delete namespace: contains resources.
	ErrorCodeResourceExists    ErrorCode = "resource_exists"     // Cannot create resource: name already in use within namespace.
	ErrorCodeResourceNotEmpty  ErrorCode = "resource_not_empty"  // Cannot delete resource: contains releases.
	ErrorCodeReleaseExists     ErrorCode = "release_exists"      // Cannot create release: the resource has a release with this version.
	ErrorCodeReleasePublic     ErrorCode = "release_public"      // Cannot change release: it is public and final.
	ErrorCodeReleaseSuperseded ErrorCode = "release_superseded"  // Cannot push or make public: a public release with the same major and minor has a higher version.
	ErrorCodeArchiveTooLarge   ErrorCode = "archive_too_large"   // Cannot create release: the archive is larger than the registry accepts.
	ErrorCodeInternalError     ErrorCode = "internal_error"      // Unexpected server error occurred.
)

// HTTP status of each known error code.
var errorCodeStatus = map[ErrorCode]int{
	ErrorCodeBadRequest:        http.StatusBadRequest,
	ErrorCodeUnauthorized:      http.StatusUnauthorized,
	ErrorCodeNotFound:          http.StatusNotFound,
	ErrorCodeNamespaceExists:   http.StatusConflict,
	ErrorCodeNamespaceNotEmpty: http.StatusConflict,
	ErrorCodeResourceExists:    http.StatusConflict,
	ErrorCodeResourceNotEmpty:  http.StatusConflict,
	ErrorCodeReleaseExists:     http.StatusConflict,
	ErrorCodeReleasePublic:     http.StatusConflict,
	ErrorCodeReleaseSuperseded: http.StatusConflict,
	ErrorCodeArchiveTooLarge:   http.StatusRequestEntityTooLarge,
	ErrorCodeInternalError:     http.StatusInternalServerError,
}

// Checks that the error code is a known value.
//
// Returns an error wrapping [ErrInvalidErrorCode] when it is not.
func validateErrorCode(code ErrorCode) error {
	if _, ok := errorCodeStatus[code]; !ok {
		return crex.Newf(ErrInvalidErrorCode, "error code %q is not a known registry error code", code)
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
