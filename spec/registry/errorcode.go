package registry

import "github.com/cruciblehq/utils-go/crex"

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

// Set of known error codes for validation.
var validErrorCodes = map[ErrorCode]bool{
	ErrorCodeBadRequest:        true,
	ErrorCodeUnauthorized:      true,
	ErrorCodeNotFound:          true,
	ErrorCodeNamespaceExists:   true,
	ErrorCodeNamespaceNotEmpty: true,
	ErrorCodeResourceExists:    true,
	ErrorCodeResourceNotEmpty:  true,
	ErrorCodeReleaseExists:     true,
	ErrorCodeReleasePublic:     true,
	ErrorCodeReleaseSuperseded: true,
	ErrorCodeArchiveTooLarge:   true,
	ErrorCodeInternalError:     true,
}

// Checks that the error code is a known value.
//
// Returns an error wrapping [ErrErrorCodeInvalid] when it is not.
func validateErrorCode(code ErrorCode) error {
	if !validErrorCodes[code] {
		return crex.Newf(ErrErrorCodeInvalid, "error code %q is not a known registry error code", code)
	}
	return nil
}
