package agent

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidErrorCode         = crex.New("invalid error code")
	ErrInvalidError             = crex.New("invalid error response")
	ErrInvalidExecMessage       = crex.New("invalid exec message")
	ErrInvalidBlueprintInfo     = crex.New("invalid blueprint info")
	ErrLeaseNotFound            = crex.New("lease not found")
	ErrImageNotFound            = crex.New("image not found")
	ErrPathNotFound             = crex.New("path not found")
	ErrContainerNotFound        = crex.New("container not found")
	ErrContainerStarted         = crex.New("container started")
	ErrContainerNotStarted      = crex.New("container not started")
	ErrBlueprintNotFound        = crex.New("blueprint not found")
	ErrBlueprintExists          = crex.New("blueprint exists")
	ErrBlueprintStarted         = crex.New("blueprint started")
	ErrBlueprintNotStarted      = crex.New("blueprint not started")
	ErrUnsupportedLocalResource = crex.New("unsupported local resource")
	ErrInvalidDigest            = crex.New("invalid digest")
	ErrEndpointNotFound         = crex.New("endpoint not found")
	ErrUnavailable              = crex.New("agent is unavailable")
	ErrNotEnrolled              = crex.New("agent is not enrolled")
	ErrClosed                   = crex.New("agent is closed")
)
