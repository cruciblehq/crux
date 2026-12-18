package agent

import "github.com/cruciblehq/crux/crex"

var (
	ErrInvalidErrorCode         = crex.New("invalid error code")
	ErrInvalidError             = crex.New("invalid error response")
	ErrInvalidExecMessage       = crex.New("invalid exec message")
	ErrInvalidExecOptions       = crex.New("invalid exec options")
	ErrInvalidBlueprintInfo     = crex.New("invalid blueprint info")
	ErrLeaseNotFound            = crex.New("lease not found")
	ErrImageNotFound            = crex.New("image not found")
	ErrPathNotFound             = crex.New("path not found")
	ErrContainerNotFound        = crex.New("container not found")
	ErrContainerRunning         = crex.New("container running")
	ErrContainerNotRunning      = crex.New("container not running")
	ErrBlueprintNotFound        = crex.New("blueprint not found")
	ErrBlueprintExists          = crex.New("blueprint exists")
	ErrBlueprintRunning         = crex.New("blueprint running")
	ErrBlueprintNotRunning      = crex.New("blueprint not running")
	ErrUnsupportedLocalResource = crex.New("unsupported local resource")
	ErrUnsupportedFile          = crex.New("unsupported file")
	ErrInvalidDigest            = crex.New("invalid digest")
	ErrEndpointNotFound         = crex.New("endpoint not found")
	ErrUnavailable              = crex.New("agent is unavailable")
	ErrNotEnrolled              = crex.New("agent is not enrolled")
	ErrClosed                   = crex.New("agent is closed")
)
